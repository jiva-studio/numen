import type { PhoneDevice } from '@/entities/identity'

/** Lists the removals that failed and are not in `reported`, which keeps the failed ones only. */
export function takeFailedRemovals(
  devices: readonly PhoneDevice[],
  reported: Set<string>,
): readonly PhoneDevice[] {
  return devices.filter((device) => {
    if (device.removal !== 'failed') {
      reported.delete(device.fingerprint)
      return false
    }
    if (reported.has(device.fingerprint)) return false
    reported.add(device.fingerprint)
    return true
  })
}
