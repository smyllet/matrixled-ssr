import type { Geometry } from './codec'

const TIMEOUT_MS = 10_000

export interface Bootstrap {
  rendererUrls: string[]
  panel: Geometry
}

export class BootstrapError extends Error {
  /** `status` is null when the platform gave no usable answer. */
  constructor(readonly status: number | null) {
    super(`Bootstrap failed: ${status ?? 'no usable answer'}`)
    this.name = 'BootstrapError'
  }
}

/**
 * The request the hardware makes. It goes through neither the API client nor the
 * cookies: a refused device token must not pass for an expired browser session.
 */
export async function fetchBootstrap(url: string, token: string): Promise<Bootstrap> {
  let status: number | null = null

  try {
    const response = await fetch(url, {
      headers: { Authorization: `Bearer ${token}` },
      credentials: 'omit',
      cache: 'no-store',
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })

    if (!response.ok) {
      status = response.status
      throw new BootstrapError(status)
    }

    const { data } = await response.json()

    return {
      rendererUrls: [...data.renderer_urls],
      panel: { width: data.panel.width, height: data.panel.height },
    }
  } catch {
    throw new BootstrapError(status)
  }
}

export type NoUsableUrlCause =
  /** The renderer has not declared any address yet. */
  | 'noneDeclared'
  /** Only `ws://`, which a page served over HTTPS cannot open. */
  | 'insecureOnly'
  /** Nothing that reads as a WebSocket address. */
  | 'invalid'

/**
 * The addresses a browser accepts to open from a page served over `pageProtocol`,
 * in the order received (ADR-0016), or the reason why there is none.
 */
export function selectUrls(
  rendererUrls: string[],
  pageProtocol: string
): { urls: string[] } | { cause: NoUsableUrlCause } {
  if (rendererUrls.length === 0) return { cause: 'noneDeclared' }

  const secure = rendererUrls.filter((url) => schemeOf(url) === 'wss:')
  const all = rendererUrls.filter((url) => ['ws:', 'wss:'].includes(schemeOf(url) ?? ''))
  const urls = pageProtocol === 'https:' ? secure : all

  if (urls.length > 0) return { urls }

  return { cause: all.length > 0 ? 'insecureOnly' : 'invalid' }
}

export function schemeOf(url: string) {
  return URL.canParse(url) ? new URL(url).protocol : null
}
