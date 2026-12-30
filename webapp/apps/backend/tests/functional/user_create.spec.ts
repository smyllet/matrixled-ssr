import User from '#models/user'
import { closeSignup, createUser } from '#tests/helpers'
import app from '@adonisjs/core/services/app'
import ace from '@adonisjs/core/services/ace'
import { test } from '@japa/runner'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import UserCreate from '../../commands/user_create.js'

const account = {
  fullName: 'Ada Lovelace',
  email: 'ada@example.test',
  password: 'secret123',
  passwordConfirmation: 'secret123',
}

async function runCommand(answers: typeof account) {
  const command = await ace.create(UserCreate, [])

  command.prompt.trap('Full name').replyWith(answers.fullName)
  command.prompt.trap('Email').replyWith(answers.email)
  command.prompt.trap('Password').replyWith(answers.password)
  command.prompt.trap('Confirm password').replyWith(answers.passwordConfirmation)

  await command.exec()

  return command
}

test.group('user:create', (group) => {
  group.each.setup(() => {
    ace.ui.switchMode('raw')
    return () => ace.ui.switchMode('normal')
  })

  test('110-3: creates an account that can sign in while sign-up is closed', async ({
    client,
    cleanup,
  }) => {
    cleanup(closeSignup())

    const command = await runCommand(account)
    command.assertSucceeded()

    const login = await client
      .post('/api/v1/auth/login')
      .json({ email: account.email, password: account.password })
    login.assertStatus(200)
  })

  test('110-3: creates an account that can sign in with a password typed between spaces', async ({
    client,
  }) => {
    const password = ' secret123 '
    const command = await runCommand({ ...account, password, passwordConfirmation: password })
    command.assertSucceeded()

    const login = await client.post('/api/v1/auth/login').json({ email: account.email, password })
    login.assertStatus(200)
  })

  /**
   * The tests around run in a booted application. Ace evaluates the command
   * before the boot, and importing too much at its top breaks every command.
   */
  test('110-3: is loaded by ace before the application boots', async ({ assert }) => {
    const { stdout } = await promisify(execFile)(process.execPath, ['ace.js', 'list'], {
      cwd: app.makePath(),
    })

    assert.include(stdout, 'user:create')
  })

  test('110-4: refuses {label}')
    .with([
      { label: 'a short name', change: { fullName: 'Al' }, message: /fullName/ },
      { label: 'an invalid email', change: { email: 'ada' }, message: /email/ },
      {
        label: 'a short password',
        change: { password: 'short', passwordConfirmation: 'short' },
        message: /password/,
      },
      {
        label: 'a wrong confirmation',
        change: { passwordConfirmation: 'secret124' },
        message: /passwordConfirmation/,
      },
    ])
    .run(async ({ assert }, { change, message }) => {
      const command = await runCommand({ ...account, ...change })

      command.assertExitCode(1)
      command.assertLogMatches(message, 'stderr')
      assert.isEmpty(await User.all())
    })

  test('110-4: refuses an email already in use', async ({ assert }) => {
    const { email } = await createUser()

    const command = await runCommand({ ...account, email })

    command.assertExitCode(1)
    command.assertLogMatches(/email has already been taken/, 'stderr')
    assert.lengthOf(await User.all(), 1)
  })
})
