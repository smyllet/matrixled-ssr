import DomainEvent from '#events/base/domain_event'
import type Device from '#models/device'

/**
 * `device` is a live reference, not a snapshot: a listener sees whatever the
 * instance holds when it runs, a later mutation from the same request included,
 * and a deleted device is still readable in memory but must not be saved or
 * queried through. Read what you need synchronously.
 */
export default abstract class DeviceEvent extends DomainEvent {
  /**
   * The renderers this change concerns. Unlike `device`, copied when the event
   * is created.
   */
  readonly rendererIds: readonly string[]

  /**
   * `previousRendererId` is the renderer the stored row named right before the
   * change. It differs from the one `device` carries when the device moved, or
   * when a concurrent request moved it after `device` was loaded.
   */
  constructor(
    public device: Device,
    previousRendererId: string = device.rendererId
  ) {
    super()

    this.rendererIds = [...new Set([previousRendererId, device.rendererId])]
  }

  get userId() {
    return this.device.userId
  }

  get id() {
    return this.device.id
  }
}
