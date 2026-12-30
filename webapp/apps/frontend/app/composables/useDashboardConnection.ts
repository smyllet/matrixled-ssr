import { Transmit } from '@adonisjs/transmit-client'

import { PersistentEventSource } from '~/lib/persistentEventSource'

/** Failed attempts in a row before the banner shows: about half a minute. */
const ATTEMPTS_BEFORE_WARNING = 5

/**
 * Whether the notification channel has been down for a while.
 *
 * SSE is the only refresh path: without it, the dashboard stops reflecting
 * anything, the user's own actions included. Silent staleness is worse than a
 * visible failure, hence this flag and the banner that reads it.
 *
 * The stream never stops trying, and the flag clears as soon as it is back.
 */
export function useDashboardConnectionLost() {
  return useState('dashboard-connection-lost', () => false)
}

/**
 * Opens the notification stream, and closes it with the calling scope.
 *
 * The client connects as soon as it is constructed and cannot be reopened, so
 * it must live exactly as long as the signed-in perimeter. Opened any earlier,
 * its request carries no session, and it would retry a refused stream all along
 * the sign-in.
 *
 * `baseUrl` is the origin of the page, never `runtimeConfig.public.apiUrl`:
 * that one defaults to `/`, which would build the protocol-relative URL
 * `//__transmit/events` and point the stream at a host named `__transmit`.
 * Same-origin also means the session cookie (`httpOnly`, `sameSite: lax`)
 * travels with the stream — in dev through the `/__transmit` proxy declared in
 * `nuxt.config.ts`, since the transmit routes sit at the backend root, outside
 * the `/api` prefix.
 *
 * `onResubscribed` runs when a channel is subscribed again after a cut:
 * whatever was sent meanwhile is lost.
 */
export function useDashboardConnection(onResubscribed: () => void) {
  const connectionLost = useDashboardConnectionLost()
  connectionLost.value = false

  const { $api } = useNuxtApp()
  const channels = new Set<string>()

  const transmit = new Transmit({
    baseUrl: window.location.origin,
    /**
     * The client defaults to `crypto.randomUUID`, which browsers only expose in
     * a secure context: it is missing when the dashboard is opened over plain
     * HTTP by LAN address. `getRandomValues` has no such restriction.
     */
    uidGenerator: () =>
      Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
        byte.toString(16).padStart(2, '0')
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
    eventSourceFactory: (url, options) =>
      new PersistentEventSource(() => new EventSource(url, options)) as unknown as EventSource,
    /** No limit: at the limit, the client would close the stream for good. */
    maxReconnectAttempts: 0,
    onReconnectAttempt: (attempt) => {
      if (attempt > ATTEMPTS_BEFORE_WARNING) {
        connectionLost.value = true
      }

      /**
       * The stream does not say why it was refused. Should the session have
       * expired, this request gets the 401 that leads to the sign-in page. The
       * first attempt is the cut itself, which the browser handles alone.
       */
      if (attempt > 1) {
        void $api.request('profile.profile.show', {}).safe()
      }
    },
    onSubscription: (channel) => {
      if (channels.has(channel)) {
        onResubscribed()
      }

      channels.add(channel)
    },
  })

  const connected = ref(false)

  transmit.on('connected', () => {
    connected.value = true
    connectionLost.value = false
  })

  transmit.on('disconnected', () => {
    connected.value = false
  })

  onScopeDispose(() => transmit.close())

  return { transmit, connected: readonly(connected) }
}
