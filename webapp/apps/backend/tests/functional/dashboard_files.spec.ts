import app from '@adonisjs/core/services/app'
import { test } from '@japa/runner'
import { existsSync } from 'node:fs'
import { mkdir, rm, writeFile } from 'node:fs/promises'

const PAGE = '<!DOCTYPE html><title>MatrixLED</title>'

/**
 * Stands in for the generated dashboard, which only the Docker image holds.
 */
async function buildDashboard() {
  const root = app.publicPath()
  if (existsSync(root)) {
    throw new Error(`${root} exists: remove it, the tests replace its content`)
  }

  await mkdir(app.publicPath('_nuxt/builds'), { recursive: true })
  await writeFile(app.publicPath('index.html'), PAGE)
  await writeFile(app.publicPath('_nuxt/Cl8M0bBx.js'), 'export {}')
  await writeFile(app.publicPath('_nuxt/builds/latest.json'), '{}')

  return () => rm(root, { recursive: true })
}

test.group('Dashboard files', (group) => {
  group.each.setup(buildDashboard)

  test('109-2 serves the dashboard on {$self}')
    .with(['/', '/login', '/scenes', '/some/page'])
    .run(async ({ client, assert }, path) => {
      const response = await client.get(path)

      response.assertStatus(200)
      response.assertHeader('content-type', 'text/html; charset=utf-8')
      response.assertHeader('cache-control', 'no-cache')
      assert.equal(response.text(), PAGE)
    })

  test('109-2 keeps the hashed files in cache, not the manifests', async ({ client }) => {
    const script = await client.get('/_nuxt/Cl8M0bBx.js')
    script.assertStatus(200)
    script.assertHeader('cache-control', 'public, max-age=31536000, immutable')

    const manifest = await client.get('/_nuxt/builds/latest.json')
    manifest.assertStatus(200)
    manifest.assertHeader('cache-control', 'no-cache')
  })

  test('109-2 answers {$self} with a JSON 404')
    .with(['/api', '/api/v1/unknown', '/__transmit/unknown', '/health/unknown', '/_nuxt/gone.js'])
    .run(async ({ client, assert }, path) => {
      const response = await client.get(path).header('accept', 'text/html')

      response.assertStatus(404)
      assert.match(response.header('content-type')!, /^application\/json/)
    })

  test('109-2 answers a write on a page with a 404', async ({ client }) => {
    const response = await client.post('/login')

    response.assertStatus(404)
  })

  test('109-2 protects the page like any other response', async ({ client, assert }) => {
    const route = await client.get('/health/live')

    for (const path of ['/', '/login']) {
      const page = await client.get(path)
      for (const name of [
        'strict-transport-security',
        'x-content-type-options',
        'x-frame-options',
      ]) {
        assert.exists(route.header(name), name)
        assert.equal(page.header(name), route.header(name), `${name} of ${path}`)
      }
    }
  })
})

test.group('Without a built dashboard', () => {
  test('109-2 answers {$self} with a JSON 404')
    .with(['/', '/login'])
    .run(async ({ client, assert }, path) => {
      const response = await client.get(path)

      response.assertStatus(404)
      assert.match(response.header('content-type')!, /^application\/json/)
    })

  test('109-2 tells that the server is live', async ({ client }) => {
    const response = await client.get('/health/live')

    response.assertStatus(200)
    response.assertBody({ status: 'ok' })
  })
})
