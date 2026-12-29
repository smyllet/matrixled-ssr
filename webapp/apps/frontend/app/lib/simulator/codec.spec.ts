import { describe, expect, it } from 'vitest'

import configVectors from '../../../../../../protocol/vectors/config.json'
import deltaVectors from '../../../../../../protocol/vectors/delta_frame.json'
import helloVectors from '../../../../../../protocol/vectors/device_hello.json'
import errorVectors from '../../../../../../protocol/vectors/error.json'
import frameVectors from '../../../../../../protocol/vectors/full_frame.json'
import type { DeltaFrame, Geometry } from './codec'
import {
  PROTOCOL_VERSION,
  RejectedMessage,
  decodeConfig,
  decodeDeltaFrame,
  decodeError,
  decodeFullFrame,
  encodeDeviceHello,
} from './codec'
import { fromHex, toHex } from './hex'

interface Vector<Fields> {
  name: string
  hex: string
  fields?: Fields
  reject?: string
}

/** Runs every vector of a file through its decoder, accepted and rejected alike. */
function checkDecoder<Fields, V extends Vector<Fields>>(
  file: { message: string; vectors: unknown },
  decode: (bytes: Uint8Array, vector: V) => Fields,
  criterion = '81-1'
) {
  describe(file.message, () => {
    it.each(file.vectors as V[])(
      `${criterion} decodes or rejects ${file.message}: $name`,
      (vector) => {
        const outcome = attempt(() => decode(fromHex(vector.hex), vector))

        expect(outcome).toEqual(
          vector.reject ? { reject: vector.reject } : { fields: vector.fields }
        )
      }
    )
  })
}

function attempt<T>(decode: () => T) {
  try {
    return { fields: decode() }
  } catch (error) {
    if (error instanceof RejectedMessage) return { reject: error.reason }
    throw error
  }
}

interface ConfigFields {
  protocol_version: number
  width: number
  height: number
  brightness: number
  target_fps: number
  status_interval_s: number
}

checkDecoder<ConfigFields, Vector<ConfigFields>>(configVectors, (bytes) => {
  const config = decodeConfig(bytes)

  return {
    protocol_version: config.protocolVersion,
    width: config.width,
    height: config.height,
    brightness: config.brightness,
    target_fps: config.targetFps,
    status_interval_s: config.statusIntervalS,
  }
})

interface FrameFields {
  sequence: number
  width: number
  height: number
  pixels: number[][][]
}

checkDecoder<FrameFields, Vector<FrameFields> & { negotiated: Geometry }>(
  frameVectors,
  (bytes, { negotiated }) => {
    const { sequence, width, height, pixels } = decodeFullFrame(bytes, negotiated)

    return {
      sequence,
      width,
      height,
      pixels: Array.from({ length: height }, (_row, y) =>
        Array.from({ length: width }, (_pixel, x) => {
          const offset = (y * width + x) * 3
          return Array.from(pixels.subarray(offset, offset + 3))
        })
      ),
    }
  }
)

checkDecoder<DeltaFrame, Vector<DeltaFrame> & { negotiated: Geometry }>(
  deltaVectors,
  (bytes, { negotiated }) => decodeDeltaFrame(bytes, negotiated),
  '49-1'
)

describe('DELTA_FRAME', () => {
  it('49-2 reads the sequence, the count and the pixel index in little-endian', () => {
    const bytes = fromHex('04' + '04030201' + '0100' + '0201ff0080')

    expect(decodeDeltaFrame(bytes, { width: 64, height: 32 })).toEqual({
      sequence: 0x01020304,
      entries: [{ index: 0x0102, r: 255, g: 0, b: 128 }],
    })
  })
})

checkDecoder<{ code: number; message: string }, Vector<{ code: number; message: string }>>(
  errorVectors,
  decodeError
)

interface HelloFields {
  protocol_version: number
  firmware_version: number
  declared_width: number
  declared_height: number
  panel_type: number
  flags: number
  token: string
}

/** A device never receives a `DEVICE_HELLO`: rejections do not apply here. */
describe('DEVICE_HELLO', () => {
  const accepted = (helloVectors.vectors as Vector<HelloFields>[]).filter(({ fields }) => fields)

  it.each(accepted)('81-1 encodes DEVICE_HELLO: $name', ({ hex, fields }) => {
    expect(fields!.protocol_version).toBe(PROTOCOL_VERSION)

    const bytes = encodeDeviceHello({
      firmwareVersion: fields!.firmware_version,
      declaredWidth: fields!.declared_width,
      declaredHeight: fields!.declared_height,
      panelType: fields!.panel_type,
      flags: fields!.flags,
      token: fields!.token,
    })

    expect(toHex(bytes)).toBe(hex)
  })

  it.each([
    ['longer than 255 bytes', 'x'.repeat(256)],
    ['not ASCII', 'mxd_é'],
  ])('refuses to encode a token that is %s', (_case, token) => {
    const encode = () =>
      encodeDeviceHello({
        firmwareVersion: 0,
        declaredWidth: 64,
        declaredHeight: 32,
        panelType: 0,
        flags: 0,
        token,
      })

    expect(encode).toThrow(RangeError)
    expect(encode).not.toThrow(token)
  })
})
