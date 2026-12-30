/**
 * Paths that never belong to the dashboard: an unknown one stays a JSON 404
 * instead of being answered with the page.
 */
export const NON_DASHBOARD_PATHS = ['/api', '/__transmit', '/health']

/**
 * Shield runs on registered routes only, which the files of the dashboard are
 * not: these repeat what `config/shield.ts` puts on every other response.
 */
export const DASHBOARD_SECURITY_HEADERS = {
  'Strict-Transport-Security': 'max-age=15552000',
  'X-Content-Type-Options': 'nosniff',
  'X-Frame-Options': 'DENY',
}

/**
 * Revalidated on each load, so that a deployment shows up at once.
 */
export const DASHBOARD_PAGE_CACHE = 'no-cache'

/**
 * The name of such a file carries the hash of its content.
 */
export const DASHBOARD_HASHED_FILE_CACHE = 'public, max-age=31536000, immutable'
