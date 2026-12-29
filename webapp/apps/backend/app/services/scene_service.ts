import DeviceUpdated from '#events/device_updated'
import SceneCreated from '#events/scene_created'
import SceneDeleted from '#events/scene_deleted'
import SceneUpdated from '#events/scene_updated'
import Device from '#models/device'
import Scene from '#models/scene'
import { isDisplayable, type Geometry } from '#shared/geometry'
import { sceneGeometryValidator, type SceneConfig } from '#validators/scene'
import db from '@adonisjs/lucid/services/db'
import { errors } from '@vinejs/vine'
import type { TransactionClientContract } from '@adonisjs/lucid/types/database'

const DEFAULT_SCENE_CONFIG: SceneConfig = { version: 1, nodes: [] }
const DEFAULT_TARGET_FPS = 30

/**
 * Business refusals travel as validation errors, in the shape every other
 * refusal comes in — the same treatment as in `DeviceService`.
 */
function refuse(field: string, rule: string, message: string): never {
  throw new errors.E_VALIDATION_ERROR([{ field, rule, message }])
}

export class SceneService {
  async getVisibleScenes(userId: string) {
    return Scene.query().where('user_id', userId).orderBy('created_at')
  }

  async getSceneById(sceneId: string) {
    return Scene.findOrFail(sceneId)
  }

  /**
   * `client` lets a caller enlist this creation in its own transaction — a
   * device generating the scene it will display, which must not survive a
   * device that fails to be written.
   */
  async createScene(
    {
      name,
      width,
      height,
      targetFps,
      config,
      userId,
    }: {
      name: string
      width: number
      height: number
      targetFps?: number
      config?: SceneConfig
      userId: string
    },
    client?: TransactionClientContract
  ) {
    const scene = await Scene.create(
      {
        name,
        width,
        height,
        userId,
        targetFps: targetFps ?? DEFAULT_TARGET_FPS,
        config: config ?? DEFAULT_SCENE_CONFIG,
      },
      client ? { client } : undefined
    )

    /**
     * `version` is a database default, so the fresh instance does not carry
     * it. Reload so the response describes the stored row.
     */
    await scene.refresh()

    /**
     * Inside a transaction the row is not there for anybody else yet: telling
     * the dashboard now would have it refetch a scene it cannot see, and tell
     * it about one that a rollback is about to remove.
     */
    if (client) {
      client.after('commit', () => SceneCreated.dispatch(scene))
    } else {
      SceneCreated.dispatch(scene)
    }

    return scene
  }

  async patchScene(
    scene: Scene,
    patch: Partial<{
      name: string
      width: number
      height: number
      targetFps: number
      config: SceneConfig
    }>
  ) {
    const mergedWidth = patch.width ?? scene.width
    const mergedHeight = patch.height ?? scene.height

    /**
     * A patch touching only one of the two dimensions can't be checked by the
     * request validator, which never sees the sibling value still in the row.
     */
    if (patch.width !== undefined || patch.height !== undefined) {
      await sceneGeometryValidator.validate({ width: mergedWidth, height: mergedHeight })

      await this.refuseIfItStrandsADevice(scene, { width: mergedWidth, height: mergedHeight })
    }

    scene.name = patch.name ?? scene.name
    scene.width = mergedWidth
    scene.height = mergedHeight
    scene.targetFps = patch.targetFps ?? scene.targetFps
    scene.config = patch.config ?? scene.config

    /**
     * Any change bumps the version, a rename included — the control plane
     * diffs on `scene_id` + `version` (docs/adr/0019-cadence-portee-par-la-scene.md)
     * and an occasional diff over a field it ignores is cheaper than the
     * bookkeeping needed to avoid it.
     *
     * Lucid answers "did anything change" by deep-comparing the attributes
     * against the loaded row, so a client repeating the whole form on every
     * save — the edit sheet does — bumps nothing until a value really moves.
     * Read before `save()`, which resets the tracking.
     */
    const modified = scene.$isDirty

    /**
     * The content and its version are committed together: a registry read in
     * between would send the new content under the old version.
     *
     * The version is incremented in SQL rather than read-modify-written in JS:
     * two patches racing on the same scene would both read the same version and
     * write the same successor, and the lost bump leaves every renderer serving
     * a stale scene until the next change.
     */
    if (modified) {
      try {
        await db.transaction(async (trx) => {
          await scene.useTransaction(trx).save()
          await Scene.query({ client: trx }).where('id', scene.id).increment('version', 1)
        })
      } finally {
        /**
         * Lucid leaves the instance bound to the transaction once it is over.
         */
        scene.$trx = undefined
      }

      /**
       * Reload so the response carries the version the database settled on.
       */
      await scene.refresh()

      SceneUpdated.dispatch(scene)
    }

    return scene
  }

  async deleteScene(scene: Scene) {
    /**
     * `ON DELETE SET NULL` detaches every device showing this scene, which is
     * a change to those rows that nothing else would announce: read them
     * before they lose the link, so the dashboards holding them refetch and
     * the control plane hears about a device that just went to a black screen.
     *
     * The lock keeps another device from being given this scene between the
     * two: it would be detached without being announced.
     */
    const detachedIds = await db.transaction(async (trx) => {
      await Scene.query({ client: trx }).where('id', scene.id).forUpdate()

      const devices = await Device.query({ client: trx }).where('scene_id', scene.id)

      await scene.useTransaction(trx).delete()

      return devices.map((device) => device.id)
    })

    SceneDeleted.dispatch(scene)

    for (const device of await Device.query().whereIn('id', detachedIds)) {
      DeviceUpdated.dispatch(device)
    }
  }

  /**
   * The mirror of the check `DeviceService` makes when a device geometry
   * moves: a scene may only be displayed on a device whose geometry is a
   * multiple of its own by the same integer factor on both axes (ADR-0018),
   * and an incompatible pair must never stay in the database
   * (docs/DATA-MODEL.md § Scene). Refusing rather than detaching, as on the
   * device side: the caller says what becomes of the assignment.
   */
  private async refuseIfItStrandsADevice(scene: Scene, geometry: Geometry) {
    const devices = await Device.query().where('scene_id', scene.id)

    const stranded = devices.find((device) => !isDisplayable(device, geometry))

    if (stranded) {
      refuse(
        'width',
        'displayableScene',
        `The scene geometry (${geometry.width}x${geometry.height}) would no longer divide the geometry of device ${stranded.name} (${stranded.width}x${stranded.height})`
      )
    }
  }
}
