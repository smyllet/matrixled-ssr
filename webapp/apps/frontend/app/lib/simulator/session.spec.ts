import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { FullFrame } from './codec'
import { fromHex, toHex } from './hex'
import { DeviceSession } from './session'

const CONFIG = '020140002000801e0a00'

class FakeWebSocket {
  static last: FakeWebSocket

  binaryType = 'blob'
  sent: Uint8Array[] = []
  closed = false
  onopen: (() => void) | null = null
  onmessage: ((event: { data: unknown }) => void) | null = null
  onclose: ((event: { code: number }) => void) | null = null

  constructor(readonly url: string) {
    // Same check as the real one, which refuses a malformed address.
    void new URL(url)
    FakeWebSocket.last = this
  }

  send(bytes: Uint8Array) {
    this.sent.push(bytes)
  }

  close() {
    this.closed = true
  }

  receive(hex: string) {
    this.onmessage?.({ data: fromHex(hex).buffer })
  }
}

function frame(sequence: number, width = 64, height = 32) {
  const bytes = new Uint8Array(9 + width * height * 3)
  const view = new DataView(bytes.buffer)

  view.setUint8(0, 0x03)
  view.setUint32(1, sequence, true)
  view.setUint16(5, width, true)
  view.setUint16(7, height, true)

  return toHex(bytes)
}

function delta(sequence: number, entries: [index: number, r: number, g: number, b: number][]) {
  const bytes = new Uint8Array(7 + entries.length * 5)
  const view = new DataView(bytes.buffer)

  view.setUint8(0, 0x04)
  view.setUint32(1, sequence, true)
  view.setUint16(5, entries.length, true)
  entries.forEach(([index, ...rgb], position) => {
    view.setUint16(7 + position * 5, index, true)
    bytes.set(rgb, 9 + position * 5)
  })

  return toHex(bytes)
}

/** The pixels that are not black, by index. */
function litPixels({ pixels }: FullFrame) {
  const lit: Record<number, number[]> = {}

  for (let index = 0; index * 3 < pixels.length; index++) {
    const rgb = Array.from(pixels.subarray(index * 3, index * 3 + 3))
    if (rgb.some((channel) => channel > 0)) lit[index] = rgb
  }

  return lit
}

function start(url = 'ws://renderer.test:8889/') {
  const frames: FullFrame[] = []
  const onChange = vi.fn()
  const session = new DeviceSession({
    url,
    token: 'mxd_test',
    onChange,
    onFrame: (received) => frames.push(received),
  })

  session.connect()

  return { session, frames, onChange, socket: FakeWebSocket.last }
}

/** A session past its handshake. */
function startConnected() {
  const started = start()

  started.socket.onopen?.()
  started.socket.receive(CONFIG)

  return started
}

describe('DeviceSession', () => {
  beforeEach(() => {
    vi.stubGlobal('WebSocket', FakeWebSocket)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('sends DEVICE_HELLO once the socket opens, and nothing before', () => {
    const { session, socket } = start()

    expect(session.phase).toBe('connecting')
    expect(socket.url).toBe('ws://renderer.test:8889/')
    expect(socket.binaryType).toBe('arraybuffer')
    expect(socket.sent).toEqual([])

    socket.onopen?.()

    expect(session.phase).toBe('handshake')
    // Version 1, firmware 1.0, 64×32, HUB75, simulated, then the token.
    expect(socket.sent.map(toHex)).toEqual(['0101000140002000000108' + '6d78645f74657374'])
  })

  it('accepts frames after CONFIG, without notifying a change for each', () => {
    const { session, socket, frames, onChange } = startConnected()

    expect(session.phase).toBe('connected')
    expect(session.config).toMatchObject({ width: 64, height: 32, brightness: 128, targetFps: 30 })

    onChange.mockClear()
    socket.receive(frame(0))
    socket.receive(frame(1))

    expect(frames.map(({ sequence }) => sequence)).toEqual([0, 1])
    expect(session.framesReceived).toBe(2)
    expect(session.lastSequence).toBe(1)
    expect(onChange).not.toHaveBeenCalled()
  })

  it('49-1 keeps the image across DELTA_FRAMEs, and replaces it on a FULL_FRAME', () => {
    const { session, socket, frames, onChange } = startConnected()

    onChange.mockClear()
    socket.receive(frame(0))
    socket.receive(delta(1, [[258, 1, 2, 3]]))
    socket.receive(
      delta(2, [
        [2047, 4, 5, 6],
        [0, 7, 8, 9],
        [0, 10, 11, 12],
      ])
    )

    expect(frames).toHaveLength(3)
    expect(frames[2]).toMatchObject({ sequence: 2, width: 64, height: 32 })
    expect(litPixels(frames[2]!)).toEqual({ 0: [10, 11, 12], 258: [1, 2, 3], 2047: [4, 5, 6] })
    expect(session.framesReceived).toBe(3)
    expect(session.lastSequence).toBe(2)
    expect(session.phase).toBe('connected')
    expect(onChange).not.toHaveBeenCalled()

    socket.receive(frame(3))
    expect(litPixels(frames[3]!)).toEqual({})
  })

  it('49-1 accepts an empty DELTA_FRAME, which only moves the sequence', () => {
    const { session, socket, frames } = startConnected()

    socket.receive(frame(0))
    socket.receive(delta(1, []))

    expect(session.phase).toBe('connected')
    expect(session.lastSequence).toBe(1)
    expect(litPixels(frames[1]!)).toEqual({})
  })

  it.each([
    ['a truncated DELTA_FRAME', delta(1, [[0, 1, 2, 3]]).slice(0, -2), 'wrong_size'],
    [
      'an index out of the panel',
      delta(1, [
        [0, 1, 2, 3],
        [2048, 1, 2, 3],
      ]),
      'geometry_mismatch',
    ],
  ])('49-1 ends on %s, without writing any of it', (_case, hex, reason) => {
    const { session, socket, frames } = startConnected()

    socket.receive(frame(0))
    socket.receive(hex)

    expect(frames).toHaveLength(1)
    expect(litPixels(frames[0]!)).toEqual({})
    expect(session.error).toEqual({ kind: 'invalidMessage', reason })
  })

  it('49-1 starts each session without the image of the previous one', () => {
    const first = startConnected()
    first.socket.receive(frame(0))
    first.session.disconnect()

    const second = startConnected()
    second.socket.receive(delta(0, [[0, 1, 2, 3]]))

    expect(second.frames).toEqual([])
    expect(second.session.error).toEqual({ kind: 'invalidMessage', reason: 'unexpected_message' })
  })

  it('refuses a frame before CONFIG', () => {
    const { session, socket, frames } = start()

    socket.onopen?.()
    socket.receive(frame(0))

    expect(frames).toEqual([])
    expect(session.phase).toBe('disconnected')
    expect(session.error).toEqual({ kind: 'invalidMessage', reason: 'unexpected_message' })
    expect(socket.closed).toBe(true)
  })

  it('applies a new CONFIG without leaving the connected phase', () => {
    const { session, socket } = startConnected()

    socket.receive('020140002000ff3c0a00')

    expect(session.phase).toBe('connected')
    expect(session.config).toMatchObject({ brightness: 255, targetFps: 60 })
  })

  it.each([
    ['an unknown type', '7f', 'unexpected_message'],
    ['a zeroed buffer', '0000', 'unexpected_message'],
    ['a DELTA_FRAME before any FULL_FRAME', delta(0, [[0, 1, 2, 3]]), 'unexpected_message'],
    ['an empty message', '', 'wrong_size'],
    ['a truncated frame', frame(0).slice(0, -2), 'wrong_size'],
    ['a frame of another geometry', frame(0, 32, 64), 'geometry_mismatch'],
    ['a CONFIG changing the geometry', '020120004000801e0a00', 'geometry_mismatch'],
  ])('ends on %s', (_case, hex, reason) => {
    const { session, socket, frames } = startConnected()

    socket.receive(hex)

    expect(frames).toEqual([])
    expect(session.phase).toBe('disconnected')
    expect(session.error).toEqual({ kind: 'invalidMessage', reason })
    expect(socket.closed).toBe(true)
  })

  it('ends on a text message', () => {
    const { session, socket } = startConnected()

    socket.onmessage?.({ data: '{}' })

    expect(session.error).toEqual({ kind: 'invalidMessage', reason: 'wrong_type' })
  })

  it('keeps the received ERROR through the close that follows', () => {
    const { session, socket } = start()
    const onclose = () => socket.onclose?.({ code: 1008 })

    socket.onopen?.()
    socket.receive('0604160061757468656e7469636174696f6e2072656675736564')
    onclose()

    expect(session.phase).toBe('disconnected')
    expect(session.error).toEqual({
      kind: 'refused',
      code: 4,
      message: 'authentication refused',
    })
  })

  it('reports a renderer that cannot be reached', () => {
    const { session, socket } = start()

    socket.onclose?.({ code: 1006 })

    expect(session.phase).toBe('disconnected')
    expect(session.error).toEqual({ kind: 'unreachable' })
  })

  it('reports a close without ERROR', () => {
    const { session, socket } = startConnected()

    socket.onclose?.({ code: 1001 })

    expect(session.phase).toBe('disconnected')
    expect(session.error).toEqual({ kind: 'closed', code: 1001 })
  })

  it('reports an address the browser refuses', () => {
    const { session } = start('not an address')

    expect(session.phase).toBe('disconnected')
    expect(session.error).toEqual({ kind: 'invalidSettings' })
  })

  it('disconnects on request, without error nor further frame', () => {
    const { session, socket, frames } = startConnected()

    session.disconnect()
    socket.receive(frame(0))
    socket.onclose?.({ code: 1005 })

    expect(session.phase).toBe('disconnected')
    expect(session.error).toBeNull()
    expect(socket.closed).toBe(true)
    expect(frames).toEqual([])
  })
})
