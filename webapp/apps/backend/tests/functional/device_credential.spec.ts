import DeviceCredentialRotated from '#events/device_credential_rotated'
import Device from '#models/device'
import { DeviceService } from '#services/device_service'
import { RendererConnections } from '#control_plane/renderer_connections'
import { connect, greet, issueRendererToken, leave } from '#tests/control_client'
import { createUser, platformRenderer } from '#tests/helpers'
import app from '@adonisjs/core/services/app'
import emitter from '@adonisjs/core/services/emitter'
import { test } from '@japa/runner'

interface RotatedPayload {
  id: string
  tokenPrefix: string
  token: string
}

function rotatedFrom(body: unknown) {
  return (body as { data: RotatedPayload }).data
}

async function pairDevice() {
  const user = await createUser()
  await platformRenderer()

  const deviceService = await app.container.make(DeviceService)
  const { device, token } = await deviceService.createDevice({
    name: 'Kitchen panel',
    width: 64,
    height: 32,
    userId: user.id,
  })

  return { user, device, token }
}

/**
 * A rotation needs the renderer to be reachable.
 */
async function platformRendererOnline(cleanup: (handler: () => Promise<void>) => void) {
  const { renderer, token } = await issueRendererToken()
  const session = await greet(token)
  cleanup(leave(session.socket, renderer.id))

  return { renderer, ...session }
}

test.group('Device credential rotation', () => {
  test('issues a new token and shows it once', async ({ client, assert, cleanup }) => {
    await platformRendererOnline(cleanup)
    const { user, device, token: previousToken } = await pairDevice()

    const response = await client.post(`/api/v1/devices/${device.id}/credential`).loginAs(user)

    response.assertStatus(200)

    const rotated = rotatedFrom(response.body())
    assert.equal(rotated.id, device.id)
    assert.isTrue(rotated.token.startsWith('mxd_'))
    assert.notEqual(rotated.token, previousToken)
    assert.notEqual(rotated.tokenPrefix, device.tokenPrefix)
    assert.notProperty(rotated, 'tokenHash')

    const stored = await Device.findOrFail(device.id)
    assert.equal(stored.tokenPrefix, rotated.tokenPrefix)

    const show = await client.get(`/api/v1/devices/${device.id}`).loginAs(user)
    assert.notProperty((show.body() as { data: object }).data, 'token')
  })

  test('invalidates the previous token immediately', async ({ client, cleanup }) => {
    await platformRendererOnline(cleanup)
    const { user, device, token: previousToken } = await pairDevice()

    const response = await client.post(`/api/v1/devices/${device.id}/credential`).loginAs(user)
    const { token } = rotatedFrom(response.body())

    const refused = await client.get('/api/v1/device/bootstrap').bearerToken(previousToken)
    refused.assertStatus(401)

    const accepted = await client.get('/api/v1/device/bootstrap').bearerToken(token)
    accepted.assertStatus(200)
  })

  test('is reserved to the owner', async ({ client }) => {
    const { device, token } = await pairDevice()
    const stranger = await createUser()

    const response = await client.post(`/api/v1/devices/${device.id}/credential`).loginAs(stranger)
    response.assertStatus(403)

    const stillValid = await client.get('/api/v1/device/bootstrap').bearerToken(token)
    stillValid.assertStatus(200)
  })

  test('requires a session', async ({ client }) => {
    const { device, token } = await pairDevice()

    const anonymous = await client.post(`/api/v1/devices/${device.id}/credential`)
    anonymous.assertStatus(401)

    /**
     * A device cannot rotate its own credential: the route belongs to the
     * dashboard, and only the session guard is consulted.
     */
    const asDevice = await client.post(`/api/v1/devices/${device.id}/credential`).bearerToken(token)
    asDevice.assertStatus(401)
  })

  test('answers 404 for an unknown device', async ({ client }) => {
    const user = await createUser()

    const response = await client
      .post('/api/v1/devices/8e0f7a52-1f4e-4c1b-9a53-5d0e3b6c2f11/credential')
      .loginAs(user)

    response.assertStatus(404)
  })

  test('emits device.credential_rotated with the new prefix', async ({ cleanup }) => {
    await platformRendererOnline(cleanup)
    const { device } = await pairDevice()
    const previousPrefix = device.tokenPrefix
    const deviceService = await app.container.make(DeviceService)

    using fakeEmitter = emitter.fake()

    await deviceService.rotateCredential(device)

    fakeEmitter.assertEmitted(
      DeviceCredentialRotated,
      ({ data }) =>
        data.id === device.id &&
        data.userId === device.userId &&
        data.device.tokenPrefix !== previousPrefix
    )
  })

  test('89-5 is refused with a named cause while the renderer is offline', async ({
    client,
    assert,
  }) => {
    const { user, device, token } = await pairDevice()

    /**
     * The row may say `online` when nothing is connected, right after a crash
     * or while a disconnection is being written. The connection decides.
     */
    const renderer = await platformRenderer()
    renderer.status = 'online'
    await renderer.save()

    const response = await client.post(`/api/v1/devices/${device.id}/credential`).loginAs(user)

    response.assertStatus(409)
    response.assertBodyContains({ errors: [{ code: 'E_RENDERER_OFFLINE' }] })

    const stored = await Device.findOrFail(device.id)
    assert.equal(stored.tokenPrefix, device.tokenPrefix)

    const stillValid = await client.get('/api/v1/device/bootstrap').bearerToken(token)
    stillValid.assertStatus(200)
  })

  test('89-5 is refused until the renderer has said hello', async ({ client, cleanup }) => {
    const { renderer, token } = await issueRendererToken()
    const socket = await connect(token)
    cleanup(leave(socket, renderer.id))
    const { user, device } = await pairDevice()

    const response = await client.post(`/api/v1/devices/${device.id}/credential`).loginAs(user)

    response.assertStatus(409)
  })

  test('89-5 hands the new hash to the renderer before returning the secret', async ({
    assert,
    cleanup,
  }) => {
    const { renderer } = await platformRendererOnline(cleanup)
    const { device } = await pairDevice()
    const deviceService = await app.container.make(DeviceService)
    const connections = await app.container.make(RendererConnections)

    /**
     * Recorded on the platform's side of the connection: what the renderer has
     * received by then says nothing about the order.
     */
    const socket = connections.get(renderer.id)!
    const send = socket.send
    const sent: string[] = []
    socket.send = function (this: typeof socket, ...args: unknown[]) {
      sent.push(String(args[0]))
      return Reflect.apply(send, this, args)
    } as typeof send

    const { device: rotated } = await deviceService.rotateCredential(device)
    const sentByThen = [...sent]

    const registry = JSON.parse(sentByThen.at(-1)!)
    assert.equal(registry.payload.devices[0].token_prefix, rotated.tokenPrefix)
    assert.equal(registry.payload.devices[0].token_hash, rotated.tokenHash)
  })
})
