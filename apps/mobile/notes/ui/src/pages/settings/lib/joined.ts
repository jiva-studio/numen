/** The devices that joined the identity since this one last showed its devices. */
import type { PhoneDevice } from '@/entities/identity'

const NOTICE_MS = 30 * 24 * 60 * 60 * 1000

/**
 * Returns the active devices linked after this device, after `seenAt` and within the 30 days before `now`, in the order
 * of the list. An empty `seenAt` is a device that never showed its devices.
 */
export function listJoinedDevices(
  devices: readonly PhoneDevice[],
  seenAt: string,
  now: number,
): readonly PhoneDevice[] {
  const own = devices.find((device) => device.isThis)
  if (own === undefined) return []
  const after = Math.max(
    Date.parse(own.addedAt),
    seenAt === '' ? 0 : Date.parse(seenAt),
    now - NOTICE_MS,
  )
  return devices.filter(
    (device) => !device.isThis && !device.isRevoked && Date.parse(device.addedAt) > after,
  )
}

/** Returns the time the newest active device was linked, `seenAt` when it is later or no device is active. */
export function getLatestLink(devices: readonly PhoneDevice[], seenAt: string): string {
  return devices
    .filter((device) => !device.isRevoked)
    .reduce(
      (latest, device) =>
        latest === '' || Date.parse(device.addedAt) > Date.parse(latest) ? device.addedAt : latest,
      seenAt,
    )
}
