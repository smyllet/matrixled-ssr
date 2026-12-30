import { resolveSignupEnabled } from '#config/signup'
import { test } from '@japa/runner'

test.group('Signup config', () => {
  test('110-5: is open by default in {nodeEnv}: {open}')
    .with([
      { nodeEnv: 'development', open: true },
      { nodeEnv: 'test', open: true },
      { nodeEnv: 'production', open: false },
    ])
    .run(({ assert }, { nodeEnv, open }) => {
      assert.equal(resolveSignupEnabled(undefined, nodeEnv), open)
    })

  test('an explicit value wins in {$self}')
    .with(['development', 'test', 'production'])
    .run(({ assert }, nodeEnv) => {
      assert.isTrue(resolveSignupEnabled(true, nodeEnv))
      assert.isFalse(resolveSignupEnabled(false, nodeEnv))
    })
})
