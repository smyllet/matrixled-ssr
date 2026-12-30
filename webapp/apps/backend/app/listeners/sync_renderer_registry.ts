import { RegistrySync } from '#control_plane/registry_sync'
import DeviceEvent from '#events/base/device_event'
import type SceneEvent from '#events/base/scene_event'
import { inject } from '@adonisjs/core'

/**
 * Sends their new registry to the renderers a change concerns.
 */
@inject()
export default class SyncRendererRegistry {
  constructor(protected registrySync: RegistrySync) {}

  async handle(event: DeviceEvent | SceneEvent) {
    if (event instanceof DeviceEvent) {
      await this.registrySync.syncAll(event.rendererIds)
      return
    }

    await this.registrySync.syncScene(event.id)
  }
}
