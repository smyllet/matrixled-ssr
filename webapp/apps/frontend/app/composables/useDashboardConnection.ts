import { Transmit } from '@adonisjs/transmit-client'

/**
 * Whether the notification channel has given up for good.
 *
 * `transmit-client` retries a dropped stream `maxReconnectAttempts` times — 5
 * by default — then stops and never tries again. That was harmless while the
 * Nuxt hooks refreshed the interface locally; now that SSE is the only refresh
 * path, the dashboard stops reflecting anything past that point, the user's own
 * actions included. Silent staleness is worse than a visible failure, hence
 * this flag and the banner that reads it.
 *
 * The client cannot recover by itself: only a new one clears this, which takes
 * the reload the banner asks for, or signing in again.
 */
export function useDashboardConnectionLost() {
  return useState('dashboard-connection-lost', () => false)
}

/**
 * Opens the notification stream, and closes it with the calling scope.
 *
 * The client connects as soon as it is constructed and cannot be reopened, so
 * it must live exactly as long as the signed-in perimeter. Opened any earlier,
 * its request carries no session, is refused, and the stream stays dead after
 * the sign-in.
 *
 * `baseUrl` is the origin of the page, never `runtimeConfig.public.apiUrl`:
 * that one defaults to `/`, which would build the protocol-relative URL
 * `//__transmit/events` and point the stream at a host named `__transmit`.
 * Same-origin also means the session cookie (`httpOnly`, `sameSite: lax`)
 * travels with the stream — in dev through the `/__transmit` proxy declared in
 * `nuxt.config.ts`, since the transmit routes sit at the backend root, outside
 * the `/api` prefix.
 */
export function useDashboardConnection() {
  const connectionLost = useDashboardConnectionLost()
  connectionLost.value = false

  const transmit = new Transmit({
    baseUrl: window.location.origin,
    /**
     * The client defaults to `crypto.randomUUID`, which browsers only expose in
     * a secure context: it is missing when the dashboard is opened over plain
     * HTTP by LAN address. `getRandomValues` has no such restriction.
     */
    uidGenerator: () =>
      Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
        byte.toString(16).padStart(2, '0'),
      ).join(''),
    /**
     * The subscription HTTP calls answer 401 once the session has expired.
     * This mirrors the `beforeError` hook of `app/plugins/api.ts`, which does
     * the same for the REST client.
     */
    onSubscribeFailed: (response) => {
      if (response.status === 401) {
        void navigateTo('/login')
      }
    },
    /**
     * Fired once `maxReconnectAttempts` is exhausted, after which the client
     * never retries. SSE being the only refresh path, the dashboard would go
     * on showing stale rows without a word — so it says so instead.
     */
    onReconnectFailed: () => {
      connectionLost.value = true
    },
  })

  const connected = ref(false)

  transmit.on('connected', () => {
    connected.value = true
  })

  transmit.on('disconnected', () => {
    connected.value = false
  })

  onScopeDispose(() => transmit.close())

  return { transmit, connected: readonly(connected) }
}
