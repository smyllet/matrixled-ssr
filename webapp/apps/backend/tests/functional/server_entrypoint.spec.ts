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
 * The suite creates its HTTP server from `tests/bootstrap.ts`, so nothing else
 * runs `bin/server.ts` and the order in which it loads the application.
 */
test.group('Server entrypoint', () => {
  test('signs a user up and in', async ({ assert, cleanup }) => {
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

    const post = (path: string, body: object) =>
      fetch(`http://localhost:${port}/api/v1/auth/${path}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      })

    const deadline = Date.now() + 20_000
    for (;;) {
      if (child.exitCode !== null || Date.now() > deadline) {
        throw new Error(`The server did not start:\n${output}`)
      }
      const reachable = await fetch(`http://localhost:${port}/`).then(
        () => true,
        () => false
      )
      if (reachable) break
      await setTimeout(100)
    }

    const credentials = { email: 'ada@example.test', password: 'secret123' }
    const signup = await post('signup', {
      ...credentials,
      fullName: 'Ada Lovelace',
      passwordConfirmation: credentials.password,
    })
    assert.equal(signup.status, 200, output)

    const login = await post('login', credentials)
    assert.equal(login.status, 200, output)
  })
})
