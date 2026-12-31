import { CONTROL_CLOSE, CONTROL_PATH } from '#constants/control'
import { closeCode, greet, issueRendererToken } from '#tests/control_client'
import app from '@adonisjs/core/services/app'
import { test } from '@japa/runner'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createServer, type AddressInfo } from 'node:net'
import { setTimeout } from 'node:timers/promises'

async function freePort() {
  const server = createServer().listen(0, 'localhost')
  await once(server, 'listening')
  const { port } = server.address() as AddressInfo
  server.close()
  await once(server, 'close')
  return port
}

/**
 * Runs the real `bin/server.ts` and waits until it answers.
 */
async function startServer(cleanup: (handler: () => Promise<void>) => void) {
  const port = await freePort()
  const child = spawn(process.execPath, ['--import=@poppinss/ts-exec', 'bin/server.ts'], {
    cwd: app.makePath(),
    env: { ...process.env, PORT: String(port) },
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  let output = ''
  child.stdout.on('data', (chunk) => (output += chunk))
  child.stderr.on('data', (chunk) => (output += chunk))
  cleanup(async () => {
    if (child.exitCode !== null || child.signalCode !== null) return
    const exited = once(child, 'exit')
    child.kill('SIGKILL')
    await exited
  })

  const url = `http://localhost:${port}`
  const deadline = Date.now() + 20_000
  for (;;) {
    if (child.exitCode !== null || Date.now() > deadline) {
      throw new Error(`The server did not start:\n${output}`)
    }
    const live = await fetch(`${url}/health/live`).then(
      (response) => response.ok,
      () => false
    )
    if (live) break
    await setTimeout(100)
  }

  const post = (path: string, body: object, headers: Record<string, string> = {}) =>
    fetch(`${url}${path}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', ...headers },
      body: JSON.stringify(body),
    })

  return { child, url, post, output: () => output }
}

const credentials = { email: 'ada@example.test', password: 'secret123' }
const signup = {
  ...credentials,
  fullName: 'Ada Lovelace',
  passwordConfirmation: credentials.password,
}

/**
 * The suite creates its HTTP server from `tests/bootstrap.ts`, so nothing else
 * runs `bin/server.ts`, the order in which it loads the application and the one
 * in which it stops.
 */
test.group('Server entrypoint', () => {
  test('signs a user up and in', async ({ assert, cleanup }) => {
    const { post, output } = await startServer(cleanup)

    const signedUp = await post('/api/v1/auth/signup', signup)
    assert.equal(signedUp.status, 200, output())

    const login = await post('/api/v1/auth/login', credentials)
    assert.equal(login.status, 200, output())
  })

  test('109-9 stops by itself with a renderer connected and a dashboard listening', async ({
    assert,
    cleanup,
  }) => {
    const { child, url, post, output } = await startServer(cleanup)

    const signedUp = await post('/api/v1/auth/signup', signup)
    assert.equal(signedUp.status, 200, output())
    const login = await post('/api/v1/auth/login', credentials)
    assert.equal(login.status, 200, output())
    const cookie = login.headers
      .getSetCookie()
      .map((header) => header.split(';')[0])
      .join('; ')

    const stream = await fetch(`${url}/__transmit/events?uid=stream-uid`, { headers: { cookie } })
    assert.equal(stream.status, 200, output())
    const streamEnded = stream.text().catch(() => 'cut')

    const { token } = await issueRendererToken()
    const { socket } = await greet(token, `${url.replace('http', 'ws')}${CONTROL_PATH}`)
    const code = closeCode(socket)

    const exited = once(child, 'exit')
    child.kill('SIGTERM')
    const outcome = await Promise.race([exited, setTimeout(8000, 'still running', { ref: false })])

    assert.deepEqual(outcome, [0, null], output())
    assert.equal(await code, CONTROL_CLOSE.goingAway)
    await streamEnded
  }).timeout(40_000)
})
