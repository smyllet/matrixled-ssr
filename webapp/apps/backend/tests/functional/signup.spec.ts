import User from '#models/user'
import { closeSignup, createUser } from '#tests/helpers'
import { test } from '@japa/runner'

const account = {
  fullName: 'Ada Lovelace',
  email: 'ada@example.test',
  password: 'secret123',
  passwordConfirmation: 'secret123',
}

test.group('Signup', () => {
  test('creates a user account', async ({ client, assert }) => {
    const response = await client.post('/api/v1/auth/signup').json(account)

    response.assertStatus(200)
    assert.isNotNull(await User.findBy('email', account.email))
  })

  test('starts from an empty users table', async ({ client }) => {
    /**
     * Same address as the previous test. `users.email` is unique, so this only
     * passes if the tables were truncated in between.
     */
    const response = await client.post('/api/v1/auth/signup').json(account)

    response.assertStatus(200)
  })

  test('tells the dashboard that sign-up is open', async ({ client }) => {
    const response = await client.get('/api/v1/auth/signup')

    response.assertStatus(200)
    response.assertBody({ data: { open: true } })
  })
})

test.group('Signup closed', (group) => {
  group.each.setup(() => closeSignup())

  test('110-1: refuses to create an account, with a named cause', async ({ client, assert }) => {
    const response = await client.post('/api/v1/auth/signup').json(account)

    response.assertStatus(403)
    assert.deepEqual(response.body() as unknown, {
      errors: [{ code: 'E_SIGNUP_CLOSED', message: 'Sign-up is closed' }],
    })
    assert.isNull(await User.findBy('email', account.email))
  })

  test('110-1: does not tell that an email is already in use', async ({ client }) => {
    const { email } = await createUser()

    const response = await client.post('/api/v1/auth/signup').json({ ...account, email })

    response.assertStatus(403)
  })

  test('110-1: still signs an existing account in', async ({ client }) => {
    const { email } = await createUser()

    const response = await client
      .post('/api/v1/auth/login')
      .json({ email, password: account.password })

    response.assertStatus(200)
  })

  test('110-2: tells the dashboard that sign-up is closed', async ({ client }) => {
    const response = await client.get('/api/v1/auth/signup')

    response.assertStatus(200)
    response.assertBody({ data: { open: false } })
  })
})
