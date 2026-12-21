/** The devices of the identity of the phone, as the core lists them. */

/**
 * Where the removal of a device stands until the account server took its revoke: none was asked for, it waits for the
 * plugins that carry it, the server ended the sessions of the device, it is held for the logs the device wrote, or it
 * failed.
 */
type DeviceRemoval = 'none' | 'pending' | 'signedOut' | 'held' | 'failed'

/**
 * One device of the identity. `isThis` marks the phone; `removalDetail` is the reason of a failed removal; `removedBy`
 * names the device that removed a revoked one, empty where the recovery words removed it, and `removedAt` is when.
 */
export interface PhoneDevice {
  readonly name: string
  readonly fingerprint: string
  readonly addedAt: string
  readonly isThis: boolean
  readonly isRevoked: boolean
  readonly removal: DeviceRemoval
  readonly removalDetail: string
  /** Whether the recovery words added the device, not another device. */
  readonly isAddedWithWords: boolean
  readonly removedBy: string
  readonly removedAt: string
}
