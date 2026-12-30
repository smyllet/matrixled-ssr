import { CONTROL_CLOSE } from '#constants/control'
import { RegistrySync } from '#control_plane/registry_sync'
import { RendererConnections } from '#control_plane/renderer_connections'
import { test } from '@japa/runner'
import { WebSocket } from 'ws'

const RENDERER = 'renderer-1'

function fakeSocket() {
  const socket = {
    readyState: WebSocket.OPEN as number,
    sent: [] as unknown[],
    closedWith: null as number | null,
    send(data: string) {
      socket.sent.push(JSON.parse(data).payload.state)
    },
    close(code: number) {
      socket.closedWith = code
      socket.readyState = WebSocket.CLOSING
    },
  }

  return socket
}

/**
 * Each read captures the state when it starts and returns it when released, as
 * a database snapshot does.
 */
function setup() {
  const connections = new RendererConnections()
  const database = { state: 0 }
  const reads: { finish(): void; fail(): void }[] = []
  const reader = {
    readRegistry() {
      const { state } = database
      return new Promise<object>((resolve, reject) => {
        reads.push({
          finish: () => resolve({ state }),
          fail: () => reject(new Error('database unavailable')),
        })
      })
    },
    findRenderersShowing: async (_sceneId: string): Promise<string[]> => [RENDERER],
  }
  const sync = new RegistrySync(connections, reader)

  function connect() {
    const socket = fakeSocket()
    connections.add(RENDERER, socket as unknown as WebSocket, CONTROL_CLOSE.superseded)
    return { socket, start: () => sync.start(RENDERER, socket as unknown as WebSocket) }
  }

  return { database, reads, reader, sync, connect }
}

const tick = () => new Promise<void>((resolve) => setImmediate(resolve))

test.group('Registry sync ordering', () => {
  test('89-4 reads again after a change that lands during a read, once', async ({ assert }) => {
    const { database, reads, sync, connect } = setup()
    const { socket, start } = connect()

    const started = start()
    await tick()
    assert.lengthOf(reads, 1)

    for (const state of [1, 2, 3]) {
      database.state = state
      sync.sync(RENDERER)
    }
    await tick()
    assert.lengthOf(reads, 1, 'the second read waits for the first registry to be sent')

    reads[0].finish()
    await started
    await tick()
    assert.lengthOf(reads, 2)

    reads[1].finish()
    await sync.idle()

    assert.deepEqual(socket.sent, [0, 3])
  })

  test('sends nothing before the hello', async ({ assert }) => {
    const { reads, sync, connect } = setup()
    connect()

    assert.isFalse(sync.canReach(RENDERER))
    await sync.sync(RENDERER)

    assert.lengthOf(reads, 0)
  })

  test('sends nothing to a connection replaced during the read', async ({ assert }) => {
    const { reads, sync, connect } = setup()
    const { socket, start } = connect()
    start()
    await tick()

    const { socket: successor } = connect()
    reads[0].finish()
    await sync.idle()

    assert.lengthOf(socket.sent, 0)
    assert.lengthOf(successor.sent, 0)
  })

  test('closes the connection of a renderer whose registry cannot be read', async ({ assert }) => {
    const { reads, sync, connect } = setup()
    const { socket, start } = connect()
    const started = start()
    await tick()

    reads[0].fail()
    await started

    assert.equal(socket.closedWith, CONTROL_CLOSE.internalError)
    assert.isFalse(sync.canReach(RENDERER))
  })

  test('syncs everybody when the renderers showing a scene cannot be found', async ({ assert }) => {
    const { reads, reader, sync, connect } = setup()
    const { start } = connect()
    start()
    await tick()
    reads[0].finish()
    await sync.idle()

    reader.findRenderersShowing = async () => {
      throw new Error('database unavailable')
    }
    sync.syncScene('scene-1')
    await tick()

    assert.lengthOf(reads, 2)
    reads[1].finish()
    await sync.idle()
  })
})
