/**
 * The device calls of the IdentityService of the core, in memory: the phone and one other device of the identity, and
 * the revoke of the other device, which then waits for the plugins that carry it, and the devices a link of the phone
 * adds.
 */
import { WIRE_ERROR_CODE } from '@numen/core-client'

/** The other device of the identity of the phone. */
export const OTHER_DEVICE = { name: 'MacBook Air', fingerprint: '09B4 E71A 3C58 D0F2 6A1E 94B7 2D0C F863' } as const

const REMOVAL_PENDING = 1

/** `getDeviceFingerprint` is the fingerprint of the phone, or undefined while it has no identity; each revoke fails while `isRevokeRaced`. */
export function createDevicesCore(getDeviceFingerprint: () => string | undefined, isRevokeRaced = false) {
  let isOtherRevoking = false
  const joined: { name: string; fingerprint: string; addedAt: string; isAddedWithWords?: boolean }[] = []
  const handlers = {
    listDevices: () => {
      const phone = getDeviceFingerprint()
      if (phone === undefined) {
        return { error: WIRE_ERROR_CODE.NO_IDENTITY, detail: 'this device has no identity' }
      }
      return {
        devices: [
          { name: 'Pixel 8', fingerprint: phone, addedAt: '2026-12-15T10:00:00Z', isThis: true },
          {
            ...OTHER_DEVICE,
            addedAt: '2026-03-12T09:00:00Z',
            removal: isOtherRevoking ? REMOVAL_PENDING : 0,
          },
          ...joined,
        ],
      }
    },
    revokeDevice: (request: { fingerprint: string }) => {
      if (request.fingerprint === getDeviceFingerprint()) {
        return {
          error: WIRE_ERROR_CODE.NOT_ALLOWED_THIS_DEVICE,
          detail: 'this device cannot revoke itself',
        }
      }
      if (request.fingerprint !== OTHER_DEVICE.fingerprint) {
        return {
          error: WIRE_ERROR_CODE.NOT_FOUND,
          detail: 'no active device has this fingerprint',
        }
      }
      if (isRevokeRaced) {
        return { error: WIRE_ERROR_CODE.REVOKE_RACED, detail: 'the chain moved' }
      }
      isOtherRevoking = true
      return {}
    },
  }
  return {
    handlers,
    /** Adds a device that joined the identity, by default through a link of the phone on 21 December 2026. */
    addDevice: (device: { name: string; fingerprint: string; addedAt?: string; isAddedWithWords?: boolean }) => {
      joined.push({ addedAt: '2026-12-21T09:00:00Z', ...device })
    },
  }
}
