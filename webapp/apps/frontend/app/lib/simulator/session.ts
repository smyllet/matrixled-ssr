import type { DeviceConfig, FullFrame, Geometry, RejectReason } from './codec'
import {
  FLAG_SIMULATED,
  MESSAGE_TYPE,
  PANEL_TYPE_HUB75,
  RejectedMessage,
  decodeConfig,
  decodeDeltaFrame,
  decodeError,
  decodeFullFrame,
  encodeDeviceHello,
} from './codec'

/** 1.0, encoded as major × 256 + minor. */
const FIRMWARE_VERSION = 0x0100

/** A browser may wait for minutes on an address where nothing answers. */
const OPEN_TIMEOUT_MS = 5000

export type SessionPhase = 'disconnected' | 'connecting' | 'handshake' | 'connected'

export type SessionError =
  /** The renderer sent an `ERROR`. */
  | { kind: 'refused'; code: number; message: string }
  /** The renderer sent something this device cannot accept. */
  | { kind: 'invalidMessage'; reason: RejectReason | 'unexpected_message' }
  /** The connection never opened. */
  | { kind: 'unreachable' }
  /** The connection closed without an `ERROR`. */
  | { kind: 'closed'; code: number }
  /** The address or the token cannot be used at all. */
  | { kind: 'invalidSettings' }

export interface SessionOptions {
  url: string
  token: string
  /** Declared in `DEVICE_HELLO`, the only one accepted afterwards. */
  geometry: Geometry
  /** Called when `phase`, `config` or `error` changes, never for a mere frame. */
  onChange: () => void
  /**
   * Called after each frame, full or delta, with the whole image. The next delta
   * writes to the same `pixels`: copy them to keep them.
   */
  onFrame: (frame: FullFrame) => void
}

/**
 * One connection to a renderer, from `DEVICE_HELLO` to the close. It never
 * reconnects: a new attempt is a new session.
 */
export class DeviceSession {
  phase: SessionPhase = 'disconnected'
  config: DeviceConfig | null = null
  error: SessionError | null = null
  lastSequence: number | null = null
  framesReceived = 0

  readonly #options: SessionOptions
  #socket: WebSocket | null = null
  #openTimeout: ReturnType<typeof setTimeout> | undefined
  /** What the panel shows, null until the first `FULL_FRAME` of the session. */
  #image: FullFrame | null = null

  constructor(options: SessionOptions) {
    this.#options = options
  }

  connect() {
    let hello: Uint8Array<ArrayBuffer>
    let socket: WebSocket

    try {
      hello = encodeDeviceHello({
        firmwareVersion: FIRMWARE_VERSION,
        declaredWidth: this.#options.geometry.width,
        declaredHeight: this.#options.geometry.height,
        panelType: PANEL_TYPE_HUB75,
        flags: FLAG_SIMULATED,
        token: this.#options.token,
      })
      // Throws on a malformed address, or on `ws://` from an HTTPS page.
      socket = new WebSocket(this.#options.url)
    } catch {
      this.#end({ kind: 'invalidSettings' })
      return
    }

    socket.binaryType = 'arraybuffer'
    socket.onopen = () => {
      clearTimeout(this.#openTimeout)
      socket.send(hello)
      this.phase = 'handshake'
      this.#options.onChange()
    }
    socket.onmessage = (event) => this.#receive(event.data)
    // A failed connection also fires `close`, the only event handled here.
    socket.onclose = (event) =>
      this.#end(
        this.phase === 'connecting' ? { kind: 'unreachable' } : { kind: 'closed', code: event.code }
      )

    this.#socket = socket
    this.#openTimeout = setTimeout(() => this.#end({ kind: 'unreachable' }), OPEN_TIMEOUT_MS)
    this.phase = 'connecting'
    this.#options.onChange()
  }

  disconnect() {
    if (this.phase !== 'disconnected') this.#end(null)
  }

  #receive(data: unknown) {
    try {
      // The protocol is binary only: a text message has no valid type.
      if (!(data instanceof ArrayBuffer)) throw new RejectedMessage('wrong_type')
      this.#handle(new Uint8Array(data))
    } catch (error) {
      if (!(error instanceof RejectedMessage)) throw error
      this.#end({ kind: 'invalidMessage', reason: error.reason })
    }
  }

  #handle(bytes: Uint8Array) {
    const type = bytes[0]

    if (type === MESSAGE_TYPE.ERROR) {
      this.#end({ kind: 'refused', ...decodeError(bytes) })
    } else if (type === MESSAGE_TYPE.CONFIG) {
      this.#applyConfig(decodeConfig(bytes))
    } else if (type === MESSAGE_TYPE.FULL_FRAME && this.config) {
      this.#show(decodeFullFrame(bytes, this.config))
    } else if (type === MESSAGE_TYPE.DELTA_FRAME && this.config && this.#image) {
      const { sequence, entries } = decodeDeltaFrame(bytes, this.config)
      const { pixels } = this.#image

      for (const { index, r, g, b } of entries) pixels.set([r, g, b], index * 3)
      this.#show({ ...this.#image, sequence })
    } else if (type === undefined) {
      throw new RejectedMessage('wrong_size')
    } else {
      this.#end({ kind: 'invalidMessage', reason: 'unexpected_message' })
    }
  }

  #show(image: FullFrame) {
    this.#image = image
    this.lastSequence = image.sequence
    this.framesReceived++
    this.#options.onFrame(image)
  }

  /**
   * `CONFIG` may come again at any time to change brightness or rate. Its
   * geometry can never differ from the declared one: the renderer refuses such
   * a device, and a later change requires a new connection.
   */
  #applyConfig(config: DeviceConfig) {
    const { geometry } = this.#options

    if (config.width !== geometry.width || config.height !== geometry.height) {
      throw new RejectedMessage('geometry_mismatch')
    }

    this.config = config
    this.phase = 'connected'
    this.#options.onChange()
  }

  /** The first cause wins: once detached, the socket's own `close` is ignored. */
  #end(error: SessionError | null) {
    const socket = this.#socket

    clearTimeout(this.#openTimeout)

    if (socket) {
      socket.onopen = socket.onmessage = socket.onclose = null
      socket.close()
      this.#socket = null
    }

    this.phase = 'disconnected'
    this.error = error
    this.#options.onChange()
  }
}
