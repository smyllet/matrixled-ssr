import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { ConnectionOptions } from './connection'
import { SimulatorConnection, simulatorsOf } from './connection'
import { FakeWebSocket } from './fakeWebSocket'
import { toHex } from './hex'

const URLS = ['ws://first.test:8889/', 'ws://second.test:8889/']

/** 128×64, brightness 128, 30 FPS. */
const CONFIG = '020180004000801e0a00'
const AUTHENTICATION_REFUSED = '06040000'

/** Longer than any retry delay, and than the wait on a silent address. */
const LONG = 60_000

function setup({
  rendererUrls = URLS,
  bootstrapStatus = 200,
  ...options
}: Partial<ConnectionOptions> & { rendererUrls?: string[]; bootstrapStatus?: number } = {}) {
  const rotate = vi.fn<ConnectionOptions['rotate']>(async () => [
    { data: { token: 'mxd_test' } },
    null,
  ])
  const fetch = vi.fn(async (_url: string, _init: RequestInit) =>
    Response.json(
      { data: { renderer_urls: rendererUrls, panel: { width: 128, height: 64, chain: 1 } } },
      { status: bootstrapStatus }
    )
  )
  vi.stubGlobal('fetch', fetch)

  const phases: string[] = []
  const connection: SimulatorConnection = new SimulatorConnection({
    rotate,
    bootstrapUrl: '/bootstrap',
    pageProtocol: 'http:',
    onChange: () => phases.push(connection.phase),
    onFrame: () => {},
    ...options,
  })

  return { connection, rotate, fetch, phases }
}

/** Lets the pending promises settle, without moving the clock. */
const settle = () => vi.advanceTimersByTimeAsync(0)

async function start(options: Parameters<typeof setup>[0] = {}) {
  const started = setup(options)
  void started.connection.connect()
  await settle()

  return started
}

async function refuse() {
  FakeWebSocket.last.onopen?.()
  FakeWebSocket.last.receive(AUTHENTICATION_REFUSED)
  await settle()
}

const openedUrls = () => FakeWebSocket.opened.map(([url]) => url)

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('WebSocket', FakeWebSocket)
  FakeWebSocket.opened = []
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('SimulatorConnection', () => {
  it('rotates, bootstraps with the fresh token, then opens a session', async () => {
    const { connection, rotate, fetch, phases } = await start()

    FakeWebSocket.last.onopen?.()
    FakeWebSocket.last.receive(CONFIG)

    expect(rotate).toHaveBeenCalledOnce()
    expect(fetch.mock.calls[0]).toMatchObject([
      '/bootstrap',
      { headers: { Authorization: 'Bearer mxd_test' } },
    ])
    expect(phases).toEqual(['rotating', 'bootstrapping', 'connecting', 'handshake', 'connected'])
    expect(connection.config).toMatchObject({ width: 128, height: 64 })
  })

  it('48-1 retries a refusal right after the rotation, on the same address and token', async () => {
    const { connection, rotate } = await start()

    await refuse()
    expect(connection.phase).toBe('retrying')
    expect(connection.error).toBeNull()

    await vi.advanceTimersByTimeAsync(500)
    FakeWebSocket.last.onopen?.()
    FakeWebSocket.last.receive(CONFIG)

    expect(connection.phase).toBe('connected')
    expect(openedUrls()).toEqual([URLS[0], URLS[0]])
    expect(rotate).toHaveBeenCalledOnce()
  })

  it('48-1 gives up after three retries', async () => {
    const { connection } = await start()

    for (let attempt = 0; attempt < 4; attempt++) {
      await refuse()
      await vi.advanceTimersByTimeAsync(2000)
    }

    expect(FakeWebSocket.opened).toHaveLength(4)
    expect(connection.phase).toBe('disconnected')
    expect(connection.error).toMatchObject({ kind: 'refused', code: 4 })
  })

  it('48-1 does not retry a refusal that comes long after the rotation', async () => {
    const { connection } = await start()

    FakeWebSocket.last.onopen?.()
    await vi.advanceTimersByTimeAsync(10_000)
    await refuse()
    await vi.advanceTimersByTimeAsync(LONG)

    expect(FakeWebSocket.opened).toHaveLength(1)
    expect(connection.error).toMatchObject({ kind: 'refused', code: 4 })
  })

  it('48-1 does not retry once a session was accepted', async () => {
    const { connection } = await start()

    FakeWebSocket.last.onopen?.()
    FakeWebSocket.last.receive(CONFIG)
    await refuse()
    await vi.advanceTimersByTimeAsync(LONG)

    expect(FakeWebSocket.opened).toHaveLength(1)
    expect(connection.error).toMatchObject({ kind: 'refused', code: 4 })
  })

  it.each([
    ['0x03', '06030000', { kind: 'refused', code: 3 }],
    ['0x08', '06080000', { kind: 'refused', code: 8 }],
    ['0x09', '06090000', { kind: 'refused', code: 9 }],
    ['0x0A', '060a0000', { kind: 'refused', code: 10 }],
    ['an invalid message', '7f', { kind: 'invalidMessage' }],
  ])('48-1 never retries %s', async (_case, hex, error) => {
    const { connection } = await start()

    FakeWebSocket.last.onopen?.()
    FakeWebSocket.last.receive(hex)
    await vi.advanceTimersByTimeAsync(LONG)

    expect(FakeWebSocket.opened).toHaveLength(1)
    expect(connection.error).toMatchObject(error)
  })

  it.each([
    [409, 'rendererOffline'],
    [404, 'rotationFailed'],
    [undefined, 'rotationFailed'],
  ])('48-2 stops when the rotation fails with %s, as %s', async (status, kind) => {
    const { connection, fetch } = await start({ rotate: async () => [null, { status }] })

    expect(connection.phase).toBe('disconnected')
    expect(connection.error).toEqual({ kind })
    expect(fetch).not.toHaveBeenCalled()
  })

  it.each([
    [401, 'tokenReplaced'],
    [500, 'bootstrapFailed'],
  ])('stops when the bootstrap answers %i, as %s', async (bootstrapStatus, kind) => {
    const { connection } = await start({ bootstrapStatus })

    expect(connection.error).toEqual({ kind })
    expect(FakeWebSocket.opened).toEqual([])
  })

  it('48-4 opens the socket with the declared address and nothing else', async () => {
    await start()

    expect(FakeWebSocket.opened).toEqual([[URLS[0]]])
  })

  it('48-5 sends a single DEVICE_HELLO, with the geometry of the device', async () => {
    await start()

    expect(FakeWebSocket.last.sent).toEqual([])
    FakeWebSocket.last.onopen?.()
    FakeWebSocket.last.receive(CONFIG)

    // Version 1, firmware 1.0, 128×64, HUB75, simulated, then the token.
    expect(FakeWebSocket.last.sent.map(toHex)).toEqual([
      '0101000180004000000108' + '6d78645f74657374',
    ])
  })

  it('tries the next address when one is closed or silent', async () => {
    const urls = ['ws://closed.test/', 'ws://silent.test/', 'ws://last.test/']
    const { connection } = await start({ rendererUrls: urls })

    FakeWebSocket.last.onclose?.({ code: 1006 })
    await settle()
    await vi.advanceTimersByTimeAsync(5000)
    FakeWebSocket.last.onopen?.()
    FakeWebSocket.last.receive(CONFIG)

    expect(openedUrls()).toEqual(urls)
    expect(connection.phase).toBe('connected')
  })

  it('48-6 says so when no address opens, and whether a certificate may be the cause', async () => {
    const { connection } = await start({
      rendererUrls: ['ws://ignored.test/', 'wss://renderer.test/'],
      pageProtocol: 'https:',
    })

    FakeWebSocket.last.onclose?.({ code: 1006 })
    await settle()

    expect(connection.phase).toBe('disconnected')
    expect(connection.error).toEqual({
      kind: 'unreachable',
      urls: ['wss://renderer.test/'],
      secure: true,
    })
  })

  it('48-6 says so, without opening anything, when the browser forbids every address', async () => {
    const { connection } = await start({ pageProtocol: 'https:' })

    expect(FakeWebSocket.opened).toEqual([])
    expect(connection.error).toEqual({ kind: 'noUsableUrl', cause: 'insecureOnly', urls: URLS })
  })

  it('opens nothing when cancelled during the rotation', async () => {
    let finish!: () => void
    const { connection, fetch, phases } = await start({
      rotate: () =>
        new Promise((resolve) => {
          finish = () => resolve([{ data: { token: 'mxd_test' } }, null])
        }),
    })

    connection.disconnect()
    finish()
    await vi.advanceTimersByTimeAsync(LONG)

    expect(fetch).not.toHaveBeenCalled()
    expect(FakeWebSocket.opened).toEqual([])
    expect(connection.phase).toBe('disconnected')
    expect(phases).toEqual(['rotating'])
  })

  it('opens nothing when cancelled during the bootstrap', async () => {
    const { connection } = setup()

    void connection.connect()
    // The bootstrap starts once the rotation has settled, and has not answered yet.
    while (connection.phase !== 'bootstrapping') await Promise.resolve()
    connection.disconnect()
    await vi.advanceTimersByTimeAsync(LONG)

    expect(FakeWebSocket.opened).toEqual([])
    expect(connection.error).toBeNull()
  })

  it('closes the session when cancelled, without trying again nor elsewhere', async () => {
    const { connection } = await start()
    const socket = FakeWebSocket.last

    connection.disconnect()
    await vi.advanceTimersByTimeAsync(LONG)

    expect(socket.closed).toBe(true)
    expect(FakeWebSocket.opened).toHaveLength(1)
    expect(connection.error).toBeNull()
  })

  it('does not retry when cancelled while waiting to', async () => {
    const { connection } = await start()

    await refuse()
    connection.disconnect()
    await vi.advanceTimersByTimeAsync(LONG)

    expect(FakeWebSocket.opened).toHaveLength(1)
    expect(connection.phase).toBe('disconnected')
  })
})

describe('SimulatorConnection, one rotation at a time', () => {
  /** A rotation that answers when the test says so. */
  function slowRotation() {
    let resolve!: (result: Awaited<ReturnType<ConnectionOptions['rotate']>>) => void
    let reject!: (error: Error) => void
    const rotate = vi.fn<ConnectionOptions['rotate']>(
      () => new Promise((...settlers) => ([resolve, reject] = settlers))
    )

    return {
      rotate,
      succeed: () => resolve([{ data: { token: 'mxd_old' } }, null]),
      refuse: () => resolve([null, { status: 500 }]),
      fail: () => reject(new Error('network')),
    }
  }

  it('does not rotate before the rotation of a cancelled connection has settled', async () => {
    const slow = slowRotation()
    const first = await start({ rotate: slow.rotate })
    first.connection.disconnect()
    const second = await start()

    expect(second.rotate).not.toHaveBeenCalled()
    expect(second.connection.phase).toBe('rotating')

    slow.succeed()
    await settle()

    expect(second.rotate).toHaveBeenCalledOnce()
    expect(second.connection.phase).toBe('connecting')
    expect(FakeWebSocket.opened).toHaveLength(1)
  })

  it('does not rotate when cancelled while waiting for its turn', async () => {
    const slow = slowRotation()
    const first = await start({ rotate: slow.rotate })
    first.connection.disconnect()
    const second = await start()
    second.connection.disconnect()
    const third = await start()

    slow.succeed()
    await settle()

    expect(second.rotate).not.toHaveBeenCalled()
    expect(third.rotate).toHaveBeenCalledOnce()
  })

  it.each(['refuse', 'fail'] as const)(
    'rotates after a rotation that ended with %s',
    async (outcome) => {
      const slow = slowRotation()
      const first = setup({ rotate: slow.rotate })
      const ended = first.connection.connect().catch(() => {})
      await settle()
      const second = await start()

      expect(second.rotate).not.toHaveBeenCalled()

      slow[outcome]()
      await ended
      await settle()

      expect(second.rotate).toHaveBeenCalledOnce()
    }
  )
})

describe('simulatorsOf', () => {
  it('48-3 leaves the hardware devices out', () => {
    const devices = [
      { id: 'panel', kind: 'hardware' as const },
      { id: 'tab', kind: 'simulator' as const },
    ]

    expect(simulatorsOf(devices).map(({ id }) => id)).toEqual(['tab'])
    expect(simulatorsOf(devices.slice(0, 1))).toEqual([])
  })
})
