/**
 * The device calls of the IdentityService of the core, in memory: the phone and one other device of the identity, and
 * the revoke of the other device, which then waits for the plugins that carry it, the devices a link of the phone
 * adds, and the devices the other device removed.
 */
import { WIRE_ERROR_CODE } from '@numen/core-client'

/** The other device of the identity of the phone. */
export const OTHER_DEVICE = { name: 'MacBook Air', fingerprint: '09B4 E71A' } as const

const REMOVAL_PENDING = 1

/** `getDeviceFingerprint` is the fingerprint of the phone, or undefined while it has no identity. */
export function createDevicesCore(getDeviceFingerprint: () => string | undefined) {
  let isOtherRevoking = false
  const joined: { name: string; fingerprint: string; addedAt: string }[] = []
  const removed: { name: string; fingerprint: string; addedAt: string; isRevoked: true; removedBy: string; removedAt: string }[] = []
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
          ...removed,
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
      isOtherRevoking = true
      return {}
    },
  }
  return {
    handlers,
    /** Adds a device that joined the identity through a link of the phone. */
    addDevice: (device: { name: string; fingerprint: string }) => {
      joined.push({ ...device, addedAt: '2026-12-21T09:00:00Z' })
    },
    /** Lists a device another device removed from the identity, by default the other device on 20 December 2026. */
    addRemovedDevice: (device: {
      name: string
      fingerprint: string
      addedAt?: string
      removedBy?: string
      removedAt?: string
    }) => {
      removed.push({
        addedAt: '2026-06-02T08:00:00Z',
        removedBy: OTHER_DEVICE.name,
        removedAt: '2026-12-20T18:40:00Z',
        ...device,
        isRevoked: true,
      })
    },
  }
}
