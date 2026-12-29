import type { NoUsableUrlCause } from './bootstrap'
import { BootstrapError, fetchBootstrap, schemeOf, selectUrls } from './bootstrap'
import type { FullFrame, Geometry } from './codec'
import type { SessionError, SessionPhase } from './session'
import { DeviceSession } from './session'

const AUTHENTICATION_REFUSED = 0x04

/**
 * The renderer may be asked for a session before it has applied the rotation.
 * This is the only refusal worth retrying, and only this soon after it (ADR-0021).
 */
const RETRY_DELAYS_MS = [500, 1000, 2000]
const ROTATION_WINDOW_MS = 10_000

/**
 * The last rotation this page asked for. Two of them in flight could be recorded
 * in either order, leaving the later connection with a dead token. It lives out
 * of any connection: cancelling one does not stop its request.
 */
let lastRotation: Promise<unknown> = Promise.resolve()

export type ConnectionPhase = SessionPhase | 'rotating' | 'bootstrapping' | 'retrying'

export type ConnectionError =
  | Exclude<SessionError, { kind: 'unreachable' | 'invalidSettings' }>
  /** The platform refused to rotate: the renderer could not learn the new token. */
  | { kind: 'rendererOffline' }
  | { kind: 'rotationFailed' }
  /** The fresh token is already dead: something else rotated it since. */
  | { kind: 'tokenReplaced' }
  | { kind: 'bootstrapFailed' }
  | { kind: 'noUsableUrl'; cause: NoUsableUrlCause; urls: string[] }
  /** None of the addresses opened. The browser never says why. */
  | { kind: 'unreachable'; urls: string[]; secure: boolean }

/** The result of `$api.request('devices.credential', …).safe()`. */
type Rotation = [{ data: { token: string } }, null] | [null, { status?: number }]

export interface ConnectionOptions {
  rotate: () => Promise<Rotation>
  bootstrapUrl: string
  /** `location.protocol`: it decides which addresses the browser can open. */
  pageProtocol: string
  /** Called when `phase`, `config` or `error` changes, and never after `disconnect()`. */
  onChange: () => void
  onFrame: (frame: FullFrame) => void
}

/** Opening the simulator cuts whoever holds the device: a panel must never be one of them. */
export function simulatorsOf<T extends { kind: 'hardware' | 'simulator' }>(devices: T[]) {
  return devices.filter(({ kind }) => kind === 'simulator')
}

/**
 * From the rotation of the credential to the end of the session. It is used
 * once: a new attempt is a new connection, with a new token. The token is held
 * here and nowhere else.
 */
export class SimulatorConnection {
  phase: ConnectionPhase = 'disconnected'
  error: ConnectionError | null = null

  readonly #options: ConnectionOptions
  #session: DeviceSession | null = null
  #cancelled = false

  constructor(options: ConnectionOptions) {
    this.#options = options
  }

  get config() {
    return this.#session?.config ?? null
  }

  get lastSequence() {
    return this.#session?.lastSequence ?? null
  }

  get framesReceived() {
    return this.#session?.framesReceived ?? 0
  }

  async connect() {
    const error = await this.#run()

    if (!this.#cancelled) this.#change('disconnected', error)
  }

  /** Also cancels an opening in progress: whatever it was waiting for is dropped. */
  disconnect() {
    if (this.#cancelled) return

    this.#cancelled = true
    this.#session?.disconnect()
    this.phase = 'disconnected'
  }

  /** Returns why the connection ended, or null once cancelled. */
  async #run(): Promise<ConnectionError | null> {
    this.#change('rotating')
    const pending = lastRotation.then(() => (this.#cancelled ? null : this.#options.rotate()))
    lastRotation = pending.catch(() => {})
    const result = await pending
    if (this.#cancelled || !result) return null

    const [rotation, refusal] = result
    if (refusal) return { kind: refusal.status === 409 ? 'rendererOffline' : 'rotationFailed' }

    const { token } = rotation.data
    const retryUntil = performance.now() + ROTATION_WINDOW_MS

    this.#change('bootstrapping')
    const bootstrap = await fetchBootstrap(this.#options.bootstrapUrl, token).catch(
      (error: BootstrapError) => error
    )
    if (this.#cancelled) return null
    if (bootstrap instanceof BootstrapError) {
      return { kind: bootstrap.status === 401 ? 'tokenReplaced' : 'bootstrapFailed' }
    }

    const { rendererUrls, panel } = bootstrap
    const selection = selectUrls(rendererUrls, this.#options.pageProtocol)
    if ('cause' in selection) {
      return { kind: 'noUsableUrl', cause: selection.cause, urls: rendererUrls }
    }

    for (const url of selection.urls) {
      const error = await this.#runOn(url, token, panel, retryUntil)
      if (this.#cancelled || !error) return null
      // Any other error means a renderer answered: the next address is the same one.
      if (error.kind !== 'unreachable' && error.kind !== 'invalidSettings') return error
    }

    return {
      kind: 'unreachable',
      urls: selection.urls,
      secure: selection.urls.some((url) => schemeOf(url) === 'wss:'),
    }
  }

  async #runOn(url: string, token: string, panel: Geometry, retryUntil: number) {
    for (const delay of [...RETRY_DELAYS_MS, null]) {
      const error = await this.#runSession(url, token, panel)

      const retry =
        !this.#cancelled &&
        delay !== null &&
        error?.kind === 'refused' &&
        error.code === AUTHENTICATION_REFUSED &&
        // Once a session was accepted, the renderer knows the token.
        this.config === null &&
        performance.now() + delay < retryUntil

      if (!retry) return error

      this.#change('retrying')
      await new Promise((resolve) => setTimeout(resolve, delay))
      if (this.#cancelled) return null
    }

    return null
  }

  #runSession(url: string, token: string, geometry: Geometry) {
    return new Promise<SessionError | null>((resolve) => {
      const session = new DeviceSession({
        url,
        token,
        geometry,
        onFrame: this.#options.onFrame,
        onChange: () => {
          if (session.phase === 'disconnected') resolve(session.error)
          else this.#change(session.phase)
        },
      })

      this.#session = session
      session.connect()
    })
  }

  #change(phase: ConnectionPhase, error: ConnectionError | null = null) {
    this.phase = phase
    this.error = error
    this.#options.onChange()
  }
}
