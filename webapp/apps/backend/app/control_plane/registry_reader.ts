import Device from '#models/device'
import Scene from '#models/scene'
import db from '@adonisjs/lucid/services/db'

function describeScene(scene: Scene) {
  return {
    scene_id: scene.id,
    version: scene.version,
    width: scene.width,
    height: scene.height,
    target_fps: scene.targetFps,
    config: scene.config,
  }
}

function describeDevice(device: Device) {
  return {
    device_id: device.id,
    token_prefix: device.tokenPrefix,
    token_hash: device.tokenHash,
    panel_type: device.panelType,
    width: device.width,
    height: device.height,
    chain_length: device.chainLength,
    brightness: device.brightness,
    max_fps: device.maxFps,
    offline_grace: device.offlineGrace,
    scene_id: device.sceneId,
  }
}

/**
 * The payload of `sync.full` (docs/PROTOCOL-CONTROL.md): the devices assigned
 * to this renderer, and each scene they reference once. The filter on the
 * renderer is the isolation between users on the platform renderer.
 *
 * Both reads see one database snapshot: under the default isolation level, a
 * scene deleted between them would be missing from a message whose devices
 * still reference it, which the renderer rejects as a whole.
 */
export async function readRegistry(rendererId: string) {
  return db.transaction(
    async (trx) => {
      const devices = await Device.query({ client: trx })
        .where('renderer_id', rendererId)
        .orderBy('id')

      const sceneIds = new Set(devices.flatMap(({ sceneId }) => sceneId ?? []))

      const scenes =
        sceneIds.size > 0
          ? await Scene.query({ client: trx })
              .whereIn('id', [...sceneIds])
              .orderBy('id')
          : []

      return { scenes: scenes.map(describeScene), devices: devices.map(describeDevice) }
    },
    { isolationLevel: 'repeatable read' }
  )
}

/**
 * The renderers serving at least one device that shows this scene.
 */
export async function findRenderersShowing(sceneId: string): Promise<string[]> {
  const rows: { renderer_id: string }[] = await db
    .from('devices')
    .where('scene_id', sceneId)
    .distinct('renderer_id')

  return rows.map((row) => row.renderer_id)
}
