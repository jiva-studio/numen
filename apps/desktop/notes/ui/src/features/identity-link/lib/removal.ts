import type { DeviceInfo, DeviceRemoval } from '@/entities/identity'
import { t } from '@/shared/lib/t'

const TEXTS: Record<DeviceRemoval, (detail: string) => string> = {
  none: () => '',
  pending: () => t('devices.removing'),
  signedOut: () => t('devices.signedOut'),
  held: () => t('devices.removalHeld'),
  failed: (reason) =>
    reason === '' ? t('devices.removalFailed') : t('devices.removalFailedReason', { reason }),
}

/** The line under a device row on its removal: empty while no removal was asked for. */
export function getRemovalText(device: DeviceInfo): string {
  return TEXTS[device.removal](device.removalDetail)
}

/** Whether the removal of the device waits for the account server, which leaves the device without a menu. */
export function isRemoving(device: DeviceInfo): boolean {
  return device.removal !== 'none' && device.removal !== 'failed'
}
