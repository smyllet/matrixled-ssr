import { defineConfig } from 'vitest/config'

/** Plain TypeScript only: neither Nuxt nor a DOM is loaded. */
export default defineConfig({
  test: {
    include: ['app/**/*.spec.ts'],
  },
})
