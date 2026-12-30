import { CONTROL_CLOSE } from '#constants/control'
import { RendererConnections } from '#control_plane/renderer_connections'
import RendererUpdated from '#events/renderer_updated'
import { rendererCredentials } from '#guards/credentials'
import Device from '#models/device'
import { DeviceService } from '#services/device_service'
import { RendererService } from '#services/renderer_service'
import { SceneService } from '#services/scene_service'
import {
  closeCode,
  connect,
  eventually,
  example,
  greet,
  issueRendererToken,
  leave,
  record,
  statusIs,
  stored,
  type HelloMessage,
  type RegistryMessage,
} from '#tests/control_client'
import { controlIdle } from '#tests/bootstrap'
import { createUser } from '#tests/helpers'
import app from '@adonisjs/core/services/app'
import emitter from '@adonisjs/core/services/emitter'
import logger from '@adonisjs/core/services/logger'
import db from '@adonisjs/lucid/services/db'
import { test } from '@japa/runner'
import { once } from 'node:events'

type Cleanup = (handler: () => Promise<void> | void) => void

const GEOMETRY = { width: 64, height: 32 }

async function services() {
  return {
    devices: await app.container.make(DeviceService),
    scenes: await app.container.make(SceneService),
    renderers: await app.container.make(RendererService),
  }
}

/**
 * The platform renderer, connected and synced.
 */
async function online(cleanup: Cleanup) {
  const { renderer, token } = await issueRendererToken()
  const session = await greet(token)
  cleanup(leave(session.socket, renderer.id))

  return { renderer, ...session }
}

async function secondOnline(cleanup: Cleanup, ownerId: string) {
  const { renderers } = await services()
  const { renderer, token } = await renderers.createRenderer({ name: 'Garage', ownerId })
  const session = await greet(token)
  cleanup(leave(session.socket, renderer.id))

  return { renderer, ...session }
}

/**
 * Waits for the last registry received to satisfy `check`.
 */
function lastRegistry(
  messages: RegistryMessage[],
  check: (payload: RegistryMessage['payload']) => boolean
) {
  return eventually(async () => check(messages.at(-1)!.payload))
}

/**
 * Settles what the control plane has queued, then lets it cross the loopback: a
 * message sent before the pong is received before it.
 */
async function settle(socket: Awaited<ReturnType<typeof connect>>) {
  await controlIdle()
  const pong = once(socket, 'pong')
  socket.ping()
  await pong
}

test.group('Renderer hello', () => {
  test('89-1 stores what a valid hello declares and announces it', async ({ assert, cleanup }) => {
    const { renderer, token } = await issueRendererToken()
    const { payload } = await example<HelloMessage>('renderer_hello')

    using fakeEmitter = emitter.fake()
    const { socket } = await greet(token)
    cleanup(leave(socket, renderer.id))

    const after = await stored(renderer.id)
    assert.equal(after.version, payload.version)
    assert.deepEqual(after.capabilities, payload.capabilities)
    assert.deepEqual(after.endpoints, payload.endpoints)

    fakeEmitter.assertEmitted(
      RendererUpdated,
      ({ data }) => data.id === renderer.id && data.renderer.version === payload.version
    )
  })

  test('89-1 refuses an invalid hello as a whole and stores nothing', async ({ assert }) => {
    const { renderer, token } = await issueRendererToken()
    const hello = await example<HelloMessage>('renderer_hello')
    hello.payload.endpoints = ['http://192.168.1.50:8889']

    const socket = await connect(token)
    const messages = record(socket)
    socket.send(JSON.stringify(hello))

    const [code, reason] = (await once(socket, 'close')) as [number, Buffer]
    assert.equal(code, CONTROL_CLOSE.invalidHello)
    assert.include(reason.toString(), 'endpoints')
    await eventually(statusIs(renderer.id, 'offline'))

    const after = await stored(renderer.id)
    assert.isNull(after.version)
    assert.isNull(after.capabilities)
    assert.isNull(after.endpoints)
    assert.lengthOf(messages, 0)
  })

  test('89-1 closes with 4000 on an address PostgreSQL cannot store', async ({
    assert,
    cleanup,
  }) => {
    const { renderer, token } = await issueRendererToken()
    const hello = await example<HelloMessage>('renderer_hello')

    for (const character of ['\u0000', '\ud800']) {
      hello.payload.endpoints = [`ws://127.0.0.1:8889/${character}`]

      const socket = await connect(token)
      cleanup(leave(socket, renderer.id))
      const closed = closeCode(socket)
      socket.send(JSON.stringify(hello))

      assert.equal(await closed, CONTROL_CLOSE.invalidHello, JSON.stringify(character))
    }
  })

  test('89-1 ignores the hello of a connection that has been replaced', async ({
    assert,
    cleanup,
  }) => {
    const { renderer, token } = await issueRendererToken()
    const findByPrefix = rendererCredentials.findByPrefix
    let release = () => {}
    let rechecking = false
    let lookups = 0

    /**
     * Holds the first connection's credential recheck, the second lookup, and
     * with it the hello waiting for its outcome.
     */
    rendererCredentials.findByPrefix = async (prefix) => {
      lookups += 1
      if (lookups === 2) {
        rechecking = true
        await new Promise<void>((resolve) => (release = resolve))
      }
      return findByPrefix(prefix)
    }
    cleanup(() => {
      rendererCredentials.findByPrefix = findByPrefix
    })

    const first = await connect(token)
    await eventually(async () => rechecking)
    first.send(JSON.stringify(await example<HelloMessage>('renderer_hello')))
    first.ping()
    await once(first, 'pong')

    const replaced = closeCode(first)
    const second = await connect(token)
    cleanup(leave(second, renderer.id))
    assert.equal(await replaced, CONTROL_CLOSE.superseded)

    release()
    await eventually(statusIs(renderer.id, 'online'))
    await settle(second)

    const after = await stored(renderer.id)
    assert.isNull(after.version)
  })

  test('89-1 ignores a second hello on the same connection', async ({ assert, cleanup }) => {
    const { renderer, socket, messages } = await online(cleanup)
    const hello = await example<HelloMessage>('renderer_hello')
    const declared = hello.payload.endpoints

    hello.payload.endpoints = ['ws://192.168.1.60:8889']
    socket.send(JSON.stringify(hello))
    /**
     * The first round trip has the hello received, the second its effects.
     */
    await settle(socket)
    await settle(socket)

    const after = await stored(renderer.id)
    assert.deepEqual(after.endpoints, declared)
    assert.lengthOf(messages, 1)
  })

  test('89-2 ignores and logs a message it cannot interpret', async ({ assert, cleanup }) => {
    const { renderer, token } = await issueRendererToken()
    const hello = await example<HelloMessage>('renderer_hello')

    const reasons: string[] = []
    const warn = logger.warn
    logger.warn = ((details: { reason?: string }) => {
      if (details.reason) reasons.push(details.reason)
    }) as typeof warn
    cleanup(() => {
      logger.warn = warn
    })

    const socket = await connect(token)
    cleanup(leave(socket, renderer.id))
    const messages = record(socket)

    socket.send(JSON.stringify({ ...hello, v: 2 }))
    socket.send(JSON.stringify({ ...hello, type: 'renderer.unheard_of' }))
    socket.send(JSON.stringify({ ...hello, payload: undefined }))
    socket.send('not json')
    socket.send('null')
    socket.send(Buffer.from([1, 2, 3]))
    await settle(socket)

    assert.deepEqual(reasons, [
      'unknown envelope version',
      'unknown type',
      'missing or invalid payload',
      'not JSON',
      'not an object',
      'binary message',
    ])
    assert.lengthOf(messages, 0)
    const after = await stored(renderer.id)
    assert.isNull(after.version)

    /**
     * The same connection still works.
     */
    socket.send(JSON.stringify(hello))
    await eventually(async () => messages.length === 1)
  })
})

test.group('Registry sync', () => {
  test('89-3 answers the hello with this renderer’s devices and their scenes', async ({
    assert,
    cleanup,
  }) => {
    const { devices, scenes, renderers } = await services()
    const user = await createUser()
    const { renderer, token } = await issueRendererToken()
    const { renderer: other } = await renderers.createRenderer({ name: 'Other', ownerId: user.id })
    const scene = await scenes.createScene({ name: 'Clock', ...GEOMETRY, userId: user.id })
    await scenes.createScene({ name: 'Unused', ...GEOMETRY, userId: user.id })

    const base = { ...GEOMETRY, userId: user.id }
    const { device: first } = await devices.createDevice({
      ...base,
      name: 'Kitchen',
      sceneId: scene.id,
      maxFps: 20,
    })
    const { device: second } = await devices.createDevice({
      ...base,
      name: 'Hallway',
      sceneId: scene.id,
      offlineGrace: null,
    })
    const { device: dark } = await devices.createDevice({ ...base, name: 'Garage' })
    await devices.createDevice({
      ...base,
      name: 'Elsewhere',
      rendererId: other.id,
      createScene: true,
    })

    const socket = await connect(token)
    cleanup(leave(socket, renderer.id))
    const messages = record(socket)

    await settle(socket)
    assert.lengthOf(messages, 0, 'nothing is sent before the hello')

    socket.send(JSON.stringify(await example<HelloMessage>('renderer_hello')))
    await eventually(async () => messages.length > 0)

    const [message] = messages
    assert.equal(message.v, 1)
    assert.equal(message.type, 'sync.full')
    assert.isNotEmpty(message.id)

    assert.sameMembers(
      message.payload.devices.map((device) => device.device_id),
      [first.id, second.id, dark.id]
    )
    assert.deepEqual(message.payload.scenes, [
      {
        scene_id: scene.id,
        version: 1,
        width: 64,
        height: 32,
        target_fps: 30,
        config: { version: 1, nodes: [] },
      },
    ])

    const sent = message.payload.devices.find((device) => device.device_id === first.id)
    assert.deepEqual(sent, {
      device_id: first.id,
      token_prefix: first.tokenPrefix,
      token_hash: first.tokenHash,
      panel_type: 'hub75',
      width: 64,
      height: 32,
      chain_length: 1,
      brightness: 128,
      max_fps: 20,
      offline_grace: 604800,
      scene_id: scene.id,
    })
    const unbounded = message.payload.devices.find((device) => device.device_id === second.id)
    assert.deepEqual(unbounded, {
      device_id: second.id,
      token_prefix: second.tokenPrefix,
      token_hash: second.tokenHash,
      panel_type: 'hub75',
      width: 64,
      height: 32,
      chain_length: 1,
      brightness: 128,
      max_fps: null,
      offline_grace: null,
      scene_id: scene.id,
    })
    assert.match(first.tokenHash, /^\$scrypt\$n=\d+,r=\d+,p=\d+\$[A-Za-z0-9+/]+\$[A-Za-z0-9+/]+$/)
  })

  test('89-3 emits the fields of the shared example', async ({ assert, cleanup }) => {
    const { devices } = await services()
    const user = await createUser()
    const { messages } = await online(cleanup)
    await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      userId: user.id,
      createScene: true,
    })
    await lastRegistry(messages, (payload) => payload.devices.length === 1)

    const expected = await example('sync_full')
    const message = messages.at(-1)!

    assert.sameMembers(Object.keys(message), Object.keys(expected))
    assert.sameMembers(Object.keys(message.payload), Object.keys(expected.payload))
    assert.sameMembers(
      Object.keys(message.payload.scenes[0]),
      Object.keys(expected.payload.scenes[0])
    )
    assert.sameMembers(
      Object.keys(message.payload.devices[0]),
      Object.keys(expected.payload.devices[0])
    )
  })

  test('89-4 follows a device from its creation to its deletion', async ({ cleanup }) => {
    const { devices } = await services()
    const user = await createUser()
    const { messages } = await online(cleanup)

    const { device } = await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      userId: user.id,
    })
    await lastRegistry(messages, (payload) => payload.devices[0]?.device_id === device.id)

    await devices.patchDevice(device, { brightness: 10 })
    await lastRegistry(messages, (payload) => payload.devices[0]?.brightness === 10)

    await devices.deleteDevice(device)
    await lastRegistry(messages, (payload) => payload.devices.length === 0)
  })

  test('89-4 follows a referenced scene, and only a referenced one', async ({
    assert,
    cleanup,
  }) => {
    const { devices, scenes } = await services()
    const user = await createUser()
    const { messages, socket } = await online(cleanup)

    const unused = await scenes.createScene({ name: 'Unused', ...GEOMETRY, userId: user.id })
    await scenes.patchScene(unused, { targetFps: 10 })
    await scenes.deleteScene(unused)
    await settle(socket)
    assert.lengthOf(messages, 1)

    const scene = await scenes.createScene({ name: 'Clock', ...GEOMETRY, userId: user.id })
    await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      sceneId: scene.id,
      userId: user.id,
    })

    await scenes.patchScene(scene, { targetFps: 10 })
    await lastRegistry(messages, ({ scenes: [sent] }) => sent?.version === 2)
    assert.equal(messages.at(-1)!.payload.scenes[0].target_fps, 10)

    await scenes.deleteScene(scene)
    await lastRegistry(
      messages,
      (payload) => payload.scenes.length === 0 && payload.devices[0].scene_id === null
    )
  })

  test('108-1 sends the texts saved on a displayed scene to its connected renderer', async ({
    client,
    assert,
    cleanup,
  }) => {
    const { devices, scenes } = await services()
    const user = await createUser()
    const { messages } = await online(cleanup)
    const scene = await scenes.createScene({ name: 'Clock', ...GEOMETRY, userId: user.id })
    await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      sceneId: scene.id,
      userId: user.id,
    })

    const node = {
      type: 'text',
      text: 'Été à Nîmes',
      x: 64,
      y: 16,
      color: '#ffb020',
      size: 'medium',
      scroll: { direction: 'left', speed: 20 },
    }
    const response = await client
      .patch(`/api/v1/scenes/${scene.id}`)
      .json({ config: { version: 1, nodes: [node] } })
      .loginAs(user)

    response.assertStatus(200)
    await lastRegistry(messages, ({ scenes: [sent] }) => sent?.version === 2)
    assert.deepEqual(messages.at(-1)!.payload.scenes[0].config, { version: 1, nodes: [node] })
  })

  test('89-4 saves a scene and its new version together, or neither', async ({ assert }) => {
    const { scenes } = await services()
    const user = await createUser()
    const scene = await scenes.createScene({ name: 'Clock', ...GEOMETRY, userId: user.id })

    /**
     * The largest integer the column holds: the increment fails.
     */
    await db.from('scenes').where('id', scene.id).update({ version: 2_147_483_647 })
    await scene.refresh()

    await assert.rejects(() => scenes.patchScene(scene, { name: 'Renamed' }))

    await scene.refresh()
    assert.equal(scene.name, 'Clock')
  })

  test('89-4 sends a moved device to both renderers', async ({ assert, cleanup }) => {
    const { devices } = await services()
    const user = await createUser()
    const from = await online(cleanup)
    const to = await secondOnline(cleanup, user.id)

    const { device } = await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      userId: user.id,
    })
    await lastRegistry(from.messages, (payload) => payload.devices.length === 1)
    await settle(to.socket)
    assert.lengthOf(to.messages, 1, 'the device does not concern this renderer yet')

    /**
     * Loaded before the move, as by a request racing with it.
     */
    const stale = await Device.findOrFail(device.id)

    await devices.patchDevice(device, { rendererId: to.renderer.id })
    await lastRegistry(from.messages, (payload) => payload.devices.length === 0)
    await lastRegistry(to.messages, (payload) => payload.devices.length === 1)

    await devices.patchDevice(stale, { brightness: 10 })
    await lastRegistry(to.messages, (payload) => payload.devices[0].brightness === 10)
  })

  test('89-4 leaves the renderer on the last of many rapid changes', async ({
    assert,
    cleanup,
  }) => {
    const { devices } = await services()
    const user = await createUser()
    const { messages, socket } = await online(cleanup)
    const { device } = await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      userId: user.id,
    })

    for (let brightness = 1; brightness <= 20; brightness += 1) {
      await devices.patchDevice(device, { brightness })
    }
    await settle(socket)

    const received = messages.flatMap(({ payload }) => payload.devices[0]?.brightness ?? [])
    assert.equal(received.at(-1), 20)
    const changes = received.filter((brightness) => brightness !== 128)
    assert.deepEqual(
      changes,
      changes.toSorted((a, b) => a - b)
    )
  })

  test('does not sync on a heartbeat', async ({ assert, cleanup }) => {
    const { renderer, messages, socket } = await online(cleanup)

    await RendererUpdated.dispatch(await stored(renderer.id))
    await settle(socket)

    assert.lengthOf(messages, 1)
  })

  test('closes a renderer it could not sync, without failing the request', async ({
    client,
    assert,
    cleanup,
  }) => {
    const { devices } = await services()
    const user = await createUser()
    const { renderer, socket } = await online(cleanup)
    const { device } = await devices.createDevice({
      name: 'Kitchen',
      ...GEOMETRY,
      userId: user.id,
    })
    await settle(socket)

    const connections = await app.container.make(RendererConnections)
    connections.get(renderer.id)!.send = () => {
      throw new Error('send failed')
    }

    const closed = closeCode(socket)
    const response = await client
      .patch(`/api/v1/devices/${device.id}`)
      .json({ brightness: 10 })
      .loginAs(user)

    response.assertStatus(200)
    assert.equal(await closed, CONTROL_CLOSE.internalError)
  })
})
