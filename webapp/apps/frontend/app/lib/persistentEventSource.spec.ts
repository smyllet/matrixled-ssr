import { Transmit } from '@adonisjs/transmit-client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { PersistentEventSource } from './persistentEventSource'

/** A browser `EventSource`, whose fate the test decides. */
class FakeEventSource extends EventTarget {
  readyState = 0
  close = vi.fn(() => {
    this.readyState = 2
  })

  accept() {
    this.readyState = 1
    this.dispatchEvent(new Event('open'))
  }

  /** The connection dropped: the browser reconnects by itself. */
  drop() {
    this.readyState = 0
    this.dispatchEvent(new Event('error'))
  }

  /** The server answered anything but a 200: the browser gives up. */
  refuse() {
    this.readyState = 2
    this.dispatchEvent(new Event('error'))
  }
}

let sources: FakeEventSource[]

function open() {
  const source = new FakeEventSource()

  sources.push(source)

  return source as unknown as EventSource
}

const latest = () => sources.at(-1)!

beforeEach(() => {
  sources = []
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('PersistentEventSource', () => {
  it('opens a new stream after the browser gave up on a refused one', () => {
    const opened = vi.fn()

    new PersistentEventSource(open).addEventListener('open', opened)
    latest().accept()
    latest().drop()
    latest().refuse()
    vi.advanceTimersByTime(999)
    expect(sources).toHaveLength(1)

    vi.advanceTimersByTime(1)
    expect(sources).toHaveLength(2)

    latest().accept()
    expect(opened).toHaveBeenCalledTimes(2)
  })

  it('leaves a dropped connection to the browser', () => {
    new PersistentEventSource(open)
    latest().accept()
    latest().drop()
    vi.advanceTimersByTime(60_000)

    expect(sources).toHaveLength(1)
  })

  it('waits longer after each refusal, up to 30 seconds, and starts over once open', () => {
    new PersistentEventSource(open)

    for (const seconds of [1, 2, 4, 8, 16, 30, 30]) {
      const count = sources.length

      latest().refuse()
      vi.advanceTimersByTime(seconds * 1000 - 1)
      expect(sources).toHaveLength(count)
      vi.advanceTimersByTime(1)
      expect(sources).toHaveLength(count + 1)
    }

    const count = sources.length

    latest().accept()
    latest().refuse()
    vi.advanceTimersByTime(1000)
    expect(sources).toHaveLength(count + 1)
  })

  it('stays closed once closed, even between two attempts', () => {
    const source = new PersistentEventSource(open)

    latest().refuse()
    source.close()
    vi.advanceTimersByTime(60_000)

    expect(sources).toHaveLength(1)
    expect(latest().close).toHaveBeenCalled()
  })

  it('makes the transmit client subscribe again after a refused reconnection', async () => {
    const requests: string[] = []

    vi.stubGlobal('fetch', async (request: Request) => {
      requests.push((await request.json()).channel)

      return new Response(null, { status: 204 })
    })

    const transmit = new Transmit({
      baseUrl: 'http://localhost',
      maxReconnectAttempts: 0,
      eventSourceFactory: () => new PersistentEventSource(open) as unknown as EventSource,
    })

    latest().accept()
    await transmit.subscription('platform').create()
    expect(requests).toEqual(['platform'])

    latest().refuse()
    await vi.advanceTimersByTimeAsync(1000)
    latest().accept()
    await vi.advanceTimersByTimeAsync(0)

    expect(requests).toEqual(['platform', 'platform'])
  })
})
