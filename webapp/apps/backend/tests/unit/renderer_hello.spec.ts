import { HELLO_MAXIMUM_LIST_LENGTH } from '#constants/control'
import { example, type HelloMessage } from '#tests/control_client'
import { rendererHelloValidator } from '#validators/renderer'
import { test } from '@japa/runner'

async function hello(payload: object = {}, capabilities: object = {}) {
  const message = await example<HelloMessage>('renderer_hello')

  return {
    ...message.payload,
    ...payload,
    capabilities: { ...message.payload.capabilities, ...capabilities },
  }
}

test.group('Renderer hello validator', () => {
  test('89-1 accepts the shared example and drops unknown fields', async ({ assert }) => {
    const payload = await hello()

    const validated = await rendererHelloValidator.validate({
      ...(await hello({}, { unheard_of: true })),
      unheard_of: true,
    })

    assert.deepEqual(validated, payload as typeof validated)
  })

  test('89-1 refuses what exceeds the bounds of the spec', async ({ assert }) => {
    const tooMany = <Item>(item: Item) =>
      Array.from({ length: HELLO_MAXIMUM_LIST_LENGTH + 1 }, () => item)

    const refused = {
      'version too long': await hello({ version: 'x'.repeat(51) }),
      'version missing': await hello({ version: undefined }),
      'version not storable': await hello({ version: '1\u0000' }),
      'no endpoint': await hello({ endpoints: [] }),
      'too many endpoints': await hello({ endpoints: Array(5).fill('ws://127.0.0.1:8889') }),
      'too many panel types': await hello({}, { panel_types: tooMany('hub75') }),
      'too many schema versions': await hello({}, { scene_schema_versions: tooMany(1) }),
      'too many nodes': await hello({}, { scene_nodes: tooMany('text') }),
      'no device': await hello({}, { max_devices: 0 }),
      'half a device': await hello({}, { max_devices: 1.5 }),
      'a number as a string': await hello({}, { max_devices: '32' }),
      'too many pixels': await hello({}, { max_pixels_per_device: 65_537 }),
    }

    for (const [name, payload] of Object.entries(refused)) {
      const [error] = await rendererHelloValidator.tryValidate(payload)
      assert.isNotNull(error, name)
    }
  })

  test('89-1 accepts the bounds themselves', async () => {
    await rendererHelloValidator.validate(
      await hello(
        { version: 'x'.repeat(50), endpoints: Array(4).fill('ws://127.0.0.1:8889') },
        { scene_nodes: Array(100).fill('text'), max_devices: 1, max_pixels_per_device: 65_536 }
      )
    )
  })
})
