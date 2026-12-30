import { fromHex } from './hex'

/** Stands for the browser's `WebSocket` in the tests. */
export class FakeWebSocket {
  static last: FakeWebSocket
  /** The arguments of every construction, in order. */
  static opened: unknown[][] = []

  binaryType = 'blob'
  sent: Uint8Array[] = []
  closed = false
  onopen: (() => void) | null = null
  onmessage: ((event: { data: unknown }) => void) | null = null
  onclose: ((event: { code: number }) => void) | null = null

  constructor(
    readonly url: string,
    ...others: unknown[]
  ) {
    // Same check as the real one, which refuses a malformed address.
    void new URL(url)
    FakeWebSocket.last = this
    FakeWebSocket.opened.push([url, ...others])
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
