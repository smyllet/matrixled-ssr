import {
  DASHBOARD_HASHED_FILE_CACHE,
  DASHBOARD_PAGE_CACHE,
  DASHBOARD_SECURITY_HEADERS,
} from '#constants/dashboard'
import app from '@adonisjs/core/services/app'
import { defineConfig } from '@adonisjs/static'
import { relative, sep } from 'node:path'

/**
 * Serves the generated dashboard from `public/`, which only the Docker image
 * fills: in development Nuxt serves it, and the folder does not exist.
 */
export default defineConfig({
  enabled: true,
  etag: true,
  lastModified: true,
  dotFiles: 'ignore',
  headers: (path) => {
    const file = relative(app.publicPath(), path).split(sep).join('/')
    /**
     * Nuxt hashes the names of everything under `_nuxt/` except the manifests
     * of `builds/`, which it rewrites in place.
     */
    const hashed = file.startsWith('_nuxt/') && !file.startsWith('_nuxt/builds/')

    return {
      ...DASHBOARD_SECURITY_HEADERS,
      'Cache-Control': hashed ? DASHBOARD_HASHED_FILE_CACHE : DASHBOARD_PAGE_CACHE,
    }
  },
})
