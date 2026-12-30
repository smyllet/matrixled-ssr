import DeviceEvent from '#events/base/device_event'

/**
 * Its own event rather than `device.updated`: the renderer serving the device
 * is sent the new prefix and hash by the rotation itself, before the secret is
 * returned, not by a listener of this event (docs/PROTOCOL-CONTROL.md
 * § Rotation d'un credential).
 */
export default class DeviceCredentialRotated extends DeviceEvent {
  readonly name = 'device.credential_rotated' as const
}
