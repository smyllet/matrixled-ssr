const FIRST_DELAY = 1000
const MAX_DELAY = 30_000

/** `EventSource.CLOSED`, spelled out because the tests run without a DOM. */
const CLOSED = 2

/**
 * An `EventSource` that outlives a refusal.
 *
 * The browser reconnects by itself when a connection drops, but gives up for
 * good on any answer other than a 200. That is what a reverse proxy gives while
 * the platform restarts, so every update would leave the open dashboards
 * without a stream. This opens a new one instead, for as long as it takes.
 *
 * It implements the only part of the interface `transmit-client` uses.
 */
export class PersistentEventSource {
  #open: () => EventSource
  #source!: EventSource
  #listeners: [type: string, listener: (event: Event) => void][] = []
  #delay = FIRST_DELAY
  #timer: ReturnType<typeof setTimeout> | undefined

  constructor(open: () => EventSource) {
    this.#open = open
    this.#connect()
  }

  addEventListener(type: string, listener: (event: Event) => void) {
    this.#listeners.push([type, listener])
    this.#source.addEventListener(type, listener)
  }

  close() {
    clearTimeout(this.#timer)
    this.#source.close()
  }

  #connect() {
    const source = this.#open()

    this.#source = source

    source.addEventListener('open', () => {
      this.#delay = FIRST_DELAY
    })

    source.addEventListener('error', () => {
      if (source.readyState !== CLOSED) {
        return
      }

      this.#timer = setTimeout(() => this.#connect(), this.#delay)
      this.#delay = Math.min(this.#delay * 2, MAX_DELAY)
    })

    for (const [type, listener] of this.#listeners) {
      source.addEventListener(type, listener)
    }
  }
}
