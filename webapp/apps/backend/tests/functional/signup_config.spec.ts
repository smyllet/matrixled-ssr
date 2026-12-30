import app from '@adonisjs/core/services/app'
import { test } from '@japa/runner'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'

const PRINT_CONFIG = `
  const { default: config } = await import('./config/signup.ts')
  console.log(config.enabled)
`

/**
 * Reads the real config in its own process: the suite has already evaluated
 * it. An empty variable counts as unset, and masks the one of a local `.env`.
 */
async function signupEnabledIn(nodeEnv: string) {
  const { stdout } = await promisify(execFile)(
    process.execPath,
    ['--import=@poppinss/ts-exec', '--input-type=module', '--eval', PRINT_CONFIG],
    {
      cwd: app.makePath(),
      env: { ...process.env, NODE_ENV: nodeEnv, SIGNUP_ENABLED: '' },
      timeout: 20_000,
    }
  )
  return stdout.trim()
}

test.group('Signup config', () => {
  test('110-5: sign-up is open in development without any configuration', async ({ assert }) => {
    assert.equal(await signupEnabledIn('development'), 'true')
  })

  test('sign-up is closed in production without any configuration', async ({ assert }) => {
    assert.equal(await signupEnabledIn('production'), 'false')
  })
})
