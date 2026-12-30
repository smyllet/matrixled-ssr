/**
 * Device side of the device protocol: what a panel sends and receives. Written
 * from `docs/PROTOCOL-DEVICE.md` alone and sharing nothing with the renderer,
 * which is what makes the simulator able to verify it.
 */

export const PROTOCOL_VERSION = 1

export const MESSAGE_TYPE = {
  DEVICE_HELLO: 0x01,
  CONFIG: 0x02,
  FULL_FRAME: 0x03,
  DELTA_FRAME: 0x04,
  ERROR: 0x06,
} as const

export const PANEL_TYPE_HUB75 = 0x00

export const FLAG_SIMULATED = 0x01

/** Error codes are a separate namespace from the message types above. */
export const ERROR_NAMES: Readonly<Record<number, string>> = {
  0x01: 'malformedMessage',
  0x02: 'frameTooLarge',
  0x03: 'geometryMismatch',
  0x04: 'authenticationRefused',
  0x05: 'authenticationTimeout',
  0x06: 'unsupportedVersion',
  0x07: 'outOfMemory',
  0x08: 'connectionReplaced',
  0x09: 'unknownDevice',
  0x0a: 'leaseExpired',
}

const HELLO_HEADER_SIZE = 11
const CONFIG_SIZE = 10
const FRAME_HEADER_SIZE = 9
const DELTA_HEADER_SIZE = 7
const DELTA_ENTRY_SIZE = 5
const ERROR_HEADER_SIZE = 4

const MAX_TOKEN_LENGTH = 255
const MAX_TARGET_FPS = 60

/** Named after the rejection reasons of `protocol/vectors/README.md`. */
export type RejectReason =
  'wrong_size' | 'wrong_type' | 'unsupported_version' | 'geometry_mismatch' | 'invalid_value'

export class RejectedMessage extends Error {
  constructor(readonly reason: RejectReason) {
    super(`Rejected message: ${reason}`)
    this.name = 'RejectedMessage'
  }
}

export interface Geometry {
  width: number
  height: number
}

export interface DeviceHello {
  firmwareVersion: number
  declaredWidth: number
  declaredHeight: number
  panelType: number
  flags: number
  token: string
}

export interface DeviceConfig extends Geometry {
  protocolVersion: number
  brightness: number
  targetFps: number
  statusIntervalS: number
}

export interface FullFrame extends Geometry {
  sequence: number
  /** RGB888, row-major. A view on the received message, not a copy. */
  pixels: Uint8Array
}

export interface DeltaEntry {
  /** `y × width + x` */
  index: number
  r: number
  g: number
  b: number
}

export interface DeltaFrame {
  sequence: number
  /** In the order of the message: the last one wins when an index is repeated. */
  entries: DeltaEntry[]
}

export interface ProtocolError {
  code: number
  message: string
}

/** Throws a `RangeError` on a token the protocol cannot carry, without quoting it. */
export function encodeDeviceHello(hello: DeviceHello): Uint8Array<ArrayBuffer> {
  const token = new TextEncoder().encode(hello.token)

  if (token.length > MAX_TOKEN_LENGTH || token.some((byte) => byte > 0x7f)) {
    throw new RangeError(`The token must be ASCII, ${MAX_TOKEN_LENGTH} bytes at most`)
  }

  const bytes = new Uint8Array(HELLO_HEADER_SIZE + token.length)
  const view = viewOf(bytes)

  view.setUint8(0, MESSAGE_TYPE.DEVICE_HELLO)
  view.setUint8(1, PROTOCOL_VERSION)
  view.setUint16(2, hello.firmwareVersion, true)
  view.setUint16(4, hello.declaredWidth, true)
  view.setUint16(6, hello.declaredHeight, true)
  view.setUint8(8, hello.panelType)
  view.setUint8(9, hello.flags)
  view.setUint8(10, token.length)
  bytes.set(token, HELLO_HEADER_SIZE)

  return bytes
}

export function decodeConfig(bytes: Uint8Array): DeviceConfig {
  expectType(bytes, MESSAGE_TYPE.CONFIG)

  // Before the size: another version may have another layout.
  if (bytes.length > 1 && bytes[1] !== PROTOCOL_VERSION) {
    throw new RejectedMessage('unsupported_version')
  }

  if (bytes.length !== CONFIG_SIZE) throw new RejectedMessage('wrong_size')

  const view = viewOf(bytes)
  const config = {
    protocolVersion: view.getUint8(1),
    width: view.getUint16(2, true),
    height: view.getUint16(4, true),
    brightness: view.getUint8(6),
    targetFps: view.getUint8(7),
    statusIntervalS: view.getUint16(8, true),
  }

  if (config.targetFps < 1 || config.targetFps > MAX_TARGET_FPS) {
    throw new RejectedMessage('invalid_value')
  }

  return config
}

/** `negotiated` is the geometry received in `CONFIG`. */
export function decodeFullFrame(bytes: Uint8Array, negotiated: Geometry): FullFrame {
  expectType(bytes, MESSAGE_TYPE.FULL_FRAME)

  if (bytes.length < FRAME_HEADER_SIZE) throw new RejectedMessage('wrong_size')

  const view = viewOf(bytes)
  const sequence = view.getUint32(1, true)
  const width = view.getUint16(5, true)
  const height = view.getUint16(7, true)

  if (bytes.length !== FRAME_HEADER_SIZE + width * height * 3) {
    throw new RejectedMessage('wrong_size')
  }

  if (width !== negotiated.width || height !== negotiated.height) {
    throw new RejectedMessage('geometry_mismatch')
  }

  return { sequence, width, height, pixels: bytes.subarray(FRAME_HEADER_SIZE) }
}

/** `negotiated` is the geometry received in `CONFIG`: no returned index is outside of it. */
export function decodeDeltaFrame(bytes: Uint8Array, negotiated: Geometry): DeltaFrame {
  expectType(bytes, MESSAGE_TYPE.DELTA_FRAME)

  if (bytes.length < DELTA_HEADER_SIZE) throw new RejectedMessage('wrong_size')

  const view = viewOf(bytes)
  const sequence = view.getUint32(1, true)
  const count = view.getUint16(5, true)

  if (bytes.length !== DELTA_HEADER_SIZE + count * DELTA_ENTRY_SIZE) {
    throw new RejectedMessage('wrong_size')
  }

  const entries: DeltaEntry[] = []

  for (let offset = DELTA_HEADER_SIZE; offset < bytes.length; offset += DELTA_ENTRY_SIZE) {
    const index = view.getUint16(offset, true)

    if (index >= negotiated.width * negotiated.height) {
      throw new RejectedMessage('geometry_mismatch')
    }

    entries.push({
      index,
      r: view.getUint8(offset + 2),
      g: view.getUint8(offset + 3),
      b: view.getUint8(offset + 4),
    })
  }

  return { sequence, entries }
}

export function decodeError(bytes: Uint8Array): ProtocolError {
  expectType(bytes, MESSAGE_TYPE.ERROR)

  if (bytes.length < ERROR_HEADER_SIZE) throw new RejectedMessage('wrong_size')

  const view = viewOf(bytes)
  const code = view.getUint8(1)

  // `msg_len` counts bytes, not characters.
  if (bytes.length !== ERROR_HEADER_SIZE + view.getUint16(2, true)) {
    throw new RejectedMessage('wrong_size')
  }

  if (code === 0) throw new RejectedMessage('invalid_value')

  return { code, message: new TextDecoder().decode(bytes.subarray(ERROR_HEADER_SIZE)) }
}

function expectType(bytes: Uint8Array, type: number) {
  if (bytes.length === 0) throw new RejectedMessage('wrong_size')
  if (bytes[0] !== type) throw new RejectedMessage('wrong_type')
}

function viewOf(bytes: Uint8Array) {
  return new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength)
}
