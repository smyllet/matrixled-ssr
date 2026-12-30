import { CONTROL_CLOSE } from '#constants/control'
import { createEnvelope } from '#control_plane/envelope'
import type { RendererConnections } from '#control_plane/renderer_connections'
import logger from '@adonisjs/core/services/logger'
import type { WebSocket } from 'ws'

/**
 * Where the registry is read from. Handed over by
 * `providers/control_plane_provider.ts` rather than imported: a provider is
 * loaded before the application boots, too early for the models.
 */
export interface RegistryReader {
  readRegistry(rendererId: string): Promise<object>
  findRenderersShowing(sceneId: string): Promise<string[]>
}

interface SyncQueue {
  /**
   * Settles once every run queued so far is over.
   */
  tail: Promise<void>
  /**
   * The run that has not started reading yet, if any. Whatever changes until
   * then, it will see.
   */
  waiting: Promise<void> | null
}

/**
 * Sends `sync.full` to the renderers, the whole registry every time
 * (docs/adr/0026-registre-complet-a-chaque-changement.md).
 *
 * A renderer trusts the last registry it received, so for one connection they
 * must leave in the order they were read. Each connection therefore reads and
 * sends one registry at a time, and the changes landing during a run share a
 * single one after it.
 *
 * No method here rejects because a sync failed: the change that caused it is
 * already committed, and must not be reported as failed.
 */
export class RegistrySync {
  /**
   * One queue per connection whose `renderer.hello` was accepted. Nothing is
   * sent to a connection that has none.
   */
  #queues = new WeakMap<WebSocket, SyncQueue>()

  #pending = new Set<Promise<void>>()

  constructor(
    protected connections: RendererConnections,
    protected reader: RegistryReader
  ) {}

  /**
   * Answers an accepted `renderer.hello`: from now on, this connection is sent
   * the registry, starting with the current one.
   */
  async start(rendererId: string, socket: WebSocket) {
    if (!this.#queues.has(socket)) {
      this.#queues.set(socket, { tail: Promise.resolve(), waiting: null })
    }

    await this.sync(rendererId)
  }

  /**
   * Whether a registry can be sent to this renderer now. Asks the connection
   * itself: `renderers.status` is written after the fact.
   */
  canReach(rendererId: string) {
    return this.#reachable(rendererId) !== null
  }

  /**
   * Sends the registry as it is now, or newer. Resolves once it has been handed
   * to the socket, or straight away when the renderer cannot be reached: its
   * next `renderer.hello` will be answered with the current registry.
   */
  async sync(rendererId: string) {
    const target = this.#reachable(rendererId)

    if (!target) return

    const { socket, queue } = target

    if (!queue.waiting) {
      const run = queue.tail.then(() => {
        /**
         * Cleared before reading: a change landing from here on may be missed
         * by this read, and needs the next one.
         */
        queue.waiting = null
        return this.#send(rendererId, socket)
      })

      queue.waiting = run
      queue.tail = run
      this.#track(run)
    }

    await queue.waiting
  }

  async syncAll(rendererIds: Iterable<string>) {
    await Promise.all([...new Set(rendererIds)].map((rendererId) => this.sync(rendererId)))
  }

  /**
   * Syncs every renderer showing this scene. One that no device references
   * concerns nobody.
   */
  async syncScene(sceneId: string) {
    if (this.connections.ids().length === 0) return

    const run = this.#findRenderersShowing(sceneId).then((ids) => this.syncAll(ids))

    this.#track(run)

    await run
  }

  /**
   * Settles once nothing is being read or sent.
   */
  async idle() {
    while (this.#pending.size > 0) {
      await Promise.allSettled(this.#pending)
    }
  }

  /**
   * When the lookup fails, any renderer may be the one left with an old scene:
   * they are all synced rather than none.
   */
  async #findRenderersShowing(sceneId: string) {
    try {
      return await this.reader.findRenderersShowing(sceneId)
    } catch (error) {
      logger.error({ err: error, sceneId }, 'Could not find the renderers showing a scene')
      return this.connections.ids()
    }
  }

  #reachable(rendererId: string) {
    const socket = this.connections.get(rendererId)
    const queue = socket && this.#queues.get(socket)

    if (!queue || !this.connections.isLive(rendererId, socket)) return null

    return { socket, queue }
  }

  /**
   * A renderer whose sync failed holds an old registry and cannot know it.
   * Closing its connection makes it reconnect, and its `renderer.hello` is
   * answered with a fresh one.
   */
  async #send(rendererId: string, socket: WebSocket) {
    try {
      if (!this.connections.isLive(rendererId, socket)) return

      const registry = await this.reader.readRegistry(rendererId)

      if (!this.connections.isLive(rendererId, socket)) return

      /**
       * Not waiting for the callback: it only fires once the bytes have left,
       * which a stalled renderer can delay until the heartbeat cuts it. A
       * connection that fails to write is closed by `ws`.
       */
      socket.send(JSON.stringify(createEnvelope('sync.full', registry)), (error) => {
        if (error) logger.warn({ err: error, rendererId }, 'Could not deliver a registry')
      })
    } catch (error) {
      logger.error({ err: error, rendererId }, 'Could not sync a renderer')
      socket.close(CONTROL_CLOSE.internalError, 'sync failed')
    }
  }

  #track(run: Promise<void>) {
    this.#pending.add(run)
    run.finally(() => this.#pending.delete(run)).catch(() => {})
  }
}
