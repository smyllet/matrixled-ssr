import Device from '#models/device'
import Scene from '#models/scene'
import User from '#models/user'
import { example, type RegistryMessage } from '#tests/control_client'
import { platformRenderer } from '#tests/helpers'
import { TokenService } from '#services/token_service'
import type { ApiClient } from '@japa/api-client'
import { test } from '@japa/runner'

interface ScenePayload {
  id: string
  name: string
  userId: string
  width: number
  height: number
  targetFps: number
  config: { version: 1; nodes: unknown[] }
  version: number
}

function sceneFrom(body: unknown) {
  return (body as { data: ScenePayload }).data
}

function scenesFrom(body: unknown) {
  return (body as { data: ScenePayload[] }).data
}

let sequence = 0

async function createUser() {
  sequence += 1

  return User.create({
    fullName: 'Ada Lovelace',
    email: `ada-${sequence}@example.test`,
    password: 'secret123',
  })
}

const TEXT_NODE = { type: 'text', text: 'Hello', x: 0, y: 9, color: '#ffb020' }
const SCROLL = { direction: 'left', speed: 20 }

function without(field: keyof typeof TEXT_NODE) {
  return Object.fromEntries(Object.entries(TEXT_NODE).filter(([key]) => key !== field))
}

function codePoint(code: number) {
  return String.fromCharCode(code)
}

/**
 * Creates a scene with these nodes, then gives them to an existing scene: both
 * ways of writing a configuration.
 */
async function writeNodes(client: ApiClient, nodes: unknown[]) {
  const user = await createUser()
  const config = { version: 1, nodes }
  const scene = { name: 'Clock', width: 64, height: 32 }

  const created = await client
    .post('/api/v1/scenes')
    .json({ ...scene, config })
    .loginAs(user)

  const empty = await client.post('/api/v1/scenes').json(scene).loginAs(user)
  const { id } = sceneFrom(empty.body())
  const patched = await client.patch(`/api/v1/scenes/${id}`).json({ config }).loginAs(user)

  return { user, created, patched }
}

test.group('Scenes', () => {
  test('rejects a config without a version field', async ({ client }) => {
    const user = await createUser()

    const response = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32, config: { nodes: [] } })
      .loginAs(user)

    response.assertStatus(422)
  })

  test('rejects a node without a type', async ({ client }) => {
    const user = await createUser()

    const response = await client
      .post('/api/v1/scenes')
      .json({
        name: 'Clock',
        width: 64,
        height: 32,
        config: { version: 1, nodes: [{ gifName: 'pacman' }] },
      })
      .loginAs(user)

    response.assertStatus(422)
  })

  test('rejects a geometry above the protocol maximum', async ({ client, assert }) => {
    const user = await createUser()

    const response = await client
      .post('/api/v1/scenes')
      .json({ name: 'Too big', width: 300, height: 300 })
      .loginAs(user)

    response.assertStatus(422)

    const [failure] = (response.body() as unknown as { errors: { message: string }[] }).errors
    assert.include(failure!.message, '300x300')
  })

  test('defaults targetFps and config when omitted', async ({ client, assert }) => {
    const user = await createUser()

    const response = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32 })
      .loginAs(user)

    response.assertStatus(201)

    const created = sceneFrom(response.body())
    assert.equal(created.targetFps, 30)
    assert.deepEqual(created.config, { version: 1, nodes: [] })
    assert.equal(created.version, 1)
  })

  test('bounds targetFps to 1..60', async ({ client }) => {
    const user = await createUser()

    const tooLow = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32, targetFps: 0 })
      .loginAs(user)

    const tooHigh = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32, targetFps: 61 })
      .loginAs(user)

    tooLow.assertStatus(422)
    tooHigh.assertStatus(422)
  })

  test('lists only the caller own scenes', async ({ client, assert }) => {
    const owner = await createUser()
    const stranger = await createUser()

    await client.post('/api/v1/scenes').json({ name: 'Mine', width: 64, height: 32 }).loginAs(owner)
    await client
      .post('/api/v1/scenes')
      .json({ name: 'Theirs', width: 64, height: 32 })
      .loginAs(stranger)

    const response = await client.get('/api/v1/scenes').loginAs(owner)

    response.assertStatus(200)
    const scenes = scenesFrom(response.body())
    assert.lengthOf(scenes, 1)
    assert.equal(scenes[0]!.name, 'Mine')
  })

  test('hides the scenes of other users', async ({ client }) => {
    const owner = await createUser()
    const stranger = await createUser()

    const creation = await client
      .post('/api/v1/scenes')
      .json({ name: 'Mine', width: 64, height: 32 })
      .loginAs(owner)

    const scene = sceneFrom(creation.body())

    const show = await client.get(`/api/v1/scenes/${scene.id}`).loginAs(stranger)
    const patch = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ name: 'Stolen' })
      .loginAs(stranger)
    const destroy = await client.delete(`/api/v1/scenes/${scene.id}`).loginAs(stranger)

    show.assertStatus(403)
    patch.assertStatus(403)
    destroy.assertStatus(403)
  })

  test('bumps version on every change, a rename included', async ({ client, assert }) => {
    const user = await createUser()

    const creation = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32 })
      .loginAs(user)

    const scene = sceneFrom(creation.body())

    const renamed = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ name: 'Renamed' })
      .loginAs(user)

    assert.equal(sceneFrom(renamed.body()).version, 2)

    const reconfigured = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ config: { version: 1, nodes: [TEXT_NODE] } })
      .loginAs(user)

    assert.equal(sceneFrom(reconfigured.body()).version, 3)
  })

  test('leaves version alone when a patch changes nothing', async ({ client, assert }) => {
    const user = await createUser()

    const creation = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32, targetFps: 30 })
      .loginAs(user)

    const scene = sceneFrom(creation.body())

    /**
     * The edit sheet submits every field it renders, not only the dirty ones,
     * so resubmitting an untouched form must not inflate the version. The
     * `config` envelope is compared by value too, not by identity.
     */
    const resubmitted = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({
        name: 'Clock',
        width: 64,
        height: 32,
        targetFps: 30,
        config: { version: 1, nodes: [] },
      })
      .loginAs(user)

    assert.equal(sceneFrom(resubmitted.body()).version, 1)
  })

  test('rejects a patch that would push a merged geometry past the maximum', async ({
    client,
    assert,
  }) => {
    const user = await createUser()

    const creation = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32 })
      .loginAs(user)

    const scene = sceneFrom(creation.body())

    const response = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ width: 2049 })
      .loginAs(user)

    response.assertStatus(422)

    const stored = await Scene.findOrFail(scene.id)
    assert.equal(stored.width, 64)
  })

  test('refuses a geometry that would strand a device showing it', async ({ client, assert }) => {
    const user = await createUser()
    const renderer = await platformRenderer()
    const credential = await new TokenService().issue('device')

    const creation = await client
      .post('/api/v1/scenes')
      .json({ name: 'Clock', width: 64, height: 32 })
      .loginAs(user)

    const scene = sceneFrom(creation.body())

    await Device.create({
      name: 'Hallway panel',
      userId: user.id,
      rendererId: renderer.id,
      sceneId: scene.id,
      width: 64,
      height: 32,
      tokenPrefix: credential.prefix,
      tokenHash: credential.hash,
    })

    /**
     * The mirror of the device-side refusal: 48x32 would leave the pair at
     * k = 1.333, which ADR-0018 rejects, and an incompatible pair must never
     * stay in the database (docs/DATA-MODEL.md § Scene).
     */
    const stranding = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ width: 48 })
      .loginAs(user)

    stranding.assertStatus(422)

    const stored = await Scene.findOrFail(scene.id)
    assert.equal(stored.width, 64)

    /**
     * Twice the device geometry is refused too — the factor divides the wrong
     * way — while halving it is accepted: the device is then k = 2.
     */
    const halved = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ width: 32, height: 16 })
      .loginAs(user)

    halved.assertStatus(200)
  })

  test('requires an authenticated user', async ({ client }) => {
    const response = await client.get('/api/v1/scenes')

    response.assertStatus(401)
  })
})

test.group('Scenes | text node', () => {
  test('107-7 refuses {title}')
    .with([
      { title: 'an unknown type', node: { type: 'gif' }, field: 'type' },
      { title: 'a missing type', node: without('type'), field: 'type' },
      { title: 'a missing text', node: without('text'), field: 'text' },
      { title: 'an empty text', node: { ...TEXT_NODE, text: '' }, field: 'text' },
      { title: 'a blank text', node: { ...TEXT_NODE, text: ' \n ' }, field: 'text' },
      { title: 'a text too long', node: { ...TEXT_NODE, text: 'a'.repeat(501) }, field: 'text' },
      { title: 'a line feed', node: { ...TEXT_NODE, text: 'a\nb' }, field: 'text' },
      { title: 'a NUL', node: { ...TEXT_NODE, text: `a${codePoint(0)}b` }, field: 'text' },
      {
        title: 'a C1 control',
        node: { ...TEXT_NODE, text: `a${codePoint(0x85)}b` },
        field: 'text',
      },
      {
        title: 'a line separator',
        node: { ...TEXT_NODE, text: `a${codePoint(0x2028)}b` },
        field: 'text',
      },
      {
        title: 'a paragraph separator',
        node: { ...TEXT_NODE, text: `a${codePoint(0x2029)}b` },
        field: 'text',
      },
      {
        title: 'a lone surrogate',
        node: { ...TEXT_NODE, text: `a${codePoint(0xd83d)}b` },
        field: 'text',
      },
      { title: 'a missing x', node: without('x'), field: 'x' },
      { title: 'an x too low', node: { ...TEXT_NODE, x: -65_537 }, field: 'x' },
      { title: 'an x too high', node: { ...TEXT_NODE, x: 65_537 }, field: 'x' },
      { title: 'a decimal x', node: { ...TEXT_NODE, x: 1.5 }, field: 'x' },
      { title: 'an x sent as a string', node: { ...TEXT_NODE, x: '1' }, field: 'x' },
      { title: 'a missing y', node: without('y'), field: 'y' },
      { title: 'a y too low', node: { ...TEXT_NODE, y: -65_537 }, field: 'y' },
      { title: 'a y too high', node: { ...TEXT_NODE, y: 65_537 }, field: 'y' },
      { title: 'a decimal y', node: { ...TEXT_NODE, y: 1.5 }, field: 'y' },
      { title: 'a missing color', node: without('color'), field: 'color' },
      { title: 'a short color', node: { ...TEXT_NODE, color: '#fff' }, field: 'color' },
      { title: 'a color with alpha', node: { ...TEXT_NODE, color: '#ffb020ff' }, field: 'color' },
      { title: 'a color without #', node: { ...TEXT_NODE, color: 'ffb020' }, field: 'color' },
      { title: 'an unknown size', node: { ...TEXT_NODE, size: 'huge' }, field: 'size' },
      {
        title: 'a scroll without direction',
        node: { ...TEXT_NODE, scroll: { speed: 20 } },
        field: 'scroll.direction',
      },
      {
        title: 'an unknown direction',
        node: { ...TEXT_NODE, scroll: { ...SCROLL, direction: 'up' } },
        field: 'scroll.direction',
      },
      {
        title: 'a scroll without speed',
        node: { ...TEXT_NODE, scroll: { direction: 'left' } },
        field: 'scroll.speed',
      },
      {
        title: 'a speed too low',
        node: { ...TEXT_NODE, scroll: { ...SCROLL, speed: 0 } },
        field: 'scroll.speed',
      },
      {
        title: 'a speed too high',
        node: { ...TEXT_NODE, scroll: { ...SCROLL, speed: 201 } },
        field: 'scroll.speed',
      },
      {
        title: 'a decimal speed',
        node: { ...TEXT_NODE, scroll: { ...SCROLL, speed: 1.5 } },
        field: 'scroll.speed',
      },
    ])
    .run(async ({ client, assert }, { node, field }) => {
      const { created, patched } = await writeNodes(client, [TEXT_NODE, node])

      for (const response of [created, patched]) {
        response.assertStatus(422)

        const { errors } = response.body() as unknown as { errors: { field: string }[] }
        assert.deepEqual(
          errors.map((error) => error.field),
          [`config.nodes.1.${field}`]
        )
      }
    })

  test('107-7 refuses a node that is not an object', async ({ client }) => {
    const { created, patched } = await writeNodes(client, ['text'])

    created.assertStatus(422)
    patched.assertStatus(422)
  })

  test('stores {title}')
    .with([
      {
        title: 'a complete node',
        node: { ...TEXT_NODE, size: 'large', scroll: { direction: 'right', speed: 20 } },
      },
      { title: 'a node without its optional fields', node: TEXT_NODE },
      { title: 'a color in capitals', node: { ...TEXT_NODE, color: '#FFB020' } },
      {
        title: 'the lowest values',
        node: {
          ...TEXT_NODE,
          text: 'a',
          x: -65_536,
          y: -65_536,
          size: 'small',
          scroll: { direction: 'left', speed: 1 },
        },
      },
      {
        title: 'the highest values',
        node: {
          ...TEXT_NODE,
          text: '😀'.repeat(500),
          x: 65_536,
          y: 65_536,
          size: 'medium',
          scroll: { direction: 'right', speed: 200 },
        },
      },
    ])
    .run(async ({ client, assert }, { node }) => {
      const { user, created, patched } = await writeNodes(client, [node])

      created.assertStatus(201)
      patched.assertStatus(200)

      for (const response of [created, patched]) {
        const scene = sceneFrom(response.body())
        assert.deepEqual(scene.config.nodes, [node])

        const stored = await Scene.findOrFail(scene.id)
        assert.deepEqual(stored.config.nodes as unknown[], [node])

        const resubmitted = await client
          .patch(`/api/v1/scenes/${scene.id}`)
          .json({ config: { version: 1, nodes: [node] } })
          .loginAs(user)
        assert.equal(sceneFrom(resubmitted.body()).version, scene.version)
      }
    })

  test('stores the text in NFC, and bounds that form', async ({ client, assert }) => {
    const text = 'é'.repeat(500)
    const { created, patched } = await writeNodes(client, [
      { ...TEXT_NODE, text: text.normalize('NFD') },
    ])

    for (const response of [created, patched]) {
      const stored = await Scene.findOrFail(sceneFrom(response.body()).id)
      assert.equal(stored.config.nodes[0]!.text, text.normalize('NFC'))
    }
  })

  test('trims the text, and drops the optional fields that are null', async ({
    client,
    assert,
  }) => {
    const { created } = await writeNodes(client, [
      { ...TEXT_NODE, text: ` ${TEXT_NODE.text}\n`, size: null, scroll: null },
    ])

    created.assertStatus(201)
    assert.deepEqual(sceneFrom(created.body()).config.nodes, [TEXT_NODE])
  })

  test('drops the fields it does not know', async ({ client, assert }) => {
    const { created } = await writeNodes(client, [{ ...TEXT_NODE, blink: true }])

    assert.deepEqual(sceneFrom(created.body()).config.nodes, [TEXT_NODE])
  })

  test('accepts the nodes of the shared example', async ({ client, assert }) => {
    const { payload } = await example<RegistryMessage>('sync_full')
    const { nodes } = payload.scenes[0]!.config as { nodes: unknown[] }

    const { created } = await writeNodes(client, nodes)

    created.assertStatus(201)
    assert.deepEqual(sceneFrom(created.body()).config.nodes, nodes)
  })
})
