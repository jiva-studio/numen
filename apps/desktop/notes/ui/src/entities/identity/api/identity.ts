/**
 * The calls of the identity: reading it, making recovery words, creating it from them, restoring it
 * from them or from the sheets of a recovery kit, saving a new kit as a PDF, and deleting it from this
 * device; the link of a device; the devices of the identity.
 */
import type { AccountClient, BackupClient, DevicesClient, LinkClient } from '@numen/core-client'
import type { Result } from '@numen/result'
import type {
  IdentityFailure,
  IdentityInfo,
  KitProof,
  LinkMode,
  LinkRole,
  WordAnswer,
} from '../lib/types'

/** The calls that keep the identity of this device. */
export const createAccountApi = (identity: AccountClient) => ({
  /** The identity of this device, or undefined when it has none. */
  getIdentity: async (): Promise<IdentityInfo | undefined> => {
    const found = await identity.get()
    if (!found.ok) throw new Error(found.error.message)
    return found.value === undefined ? undefined : { ...found.value }
  },

  /** Twelve new recovery words; the core keeps none of them. */
  generateWords: (): Promise<readonly string[]> => identity.generateWords(),

  /** Keeps an identity on this device for the twelve `words`. */
  createIdentity: (words: readonly string[]): Promise<Result<IdentityInfo, IdentityFailure>> =>
    identity.create(words),

  /** Restores the identity of the twelve `words` on this device; the core writes it at once. */
  startRestore: (
    words: readonly string[],
    isUnmarkedConfirmed: boolean,
    isUnsavedReplaced = false,
  ): Promise<Result<undefined, IdentityFailure>> =>
    identity.startRestore(words, isUnmarkedConfirmed, isUnsavedReplaced),

  /** Removes the identity from this device. */
  deleteIdentity: (): Promise<void> => identity.delete(),

  /**
   * Saves a new kit of three sheets as a PDF where the person chooses, once `proof` fits the account
   * of this device: true when it was saved, false when no file was chosen. Without a proof the words this
   * device keeps until the backup prove it.
   */
  saveKit: (proof?: KitProof): Promise<Result<boolean, IdentityFailure>> => identity.saveKit(proof),

  /** Restores the identity of two `sheets` of a kit on this device; the core writes it at once. */
  startRestoreFromKit: (
    sheets: readonly (readonly string[])[],
    isUnmarkedConfirmed: boolean,
    isUnsavedReplaced = false,
  ): Promise<Result<undefined, IdentityFailure>> =>
    identity.startRestoreFromKit(sheets, isUnmarkedConfirmed, isUnsavedReplaced),
})

/** The calls of a link of this device to an account. */
export const createDeviceLinkApi = (identity: LinkClient) => ({
  /** Starts a link of this device: the host that has the account, or the joiner that has none. */
  startLink: (role: LinkRole, mode: LinkMode, scannedText: string) =>
    identity.startLink(role, mode, scannedText),

  /** The link in progress. */
  getLink: () => identity.getLink(),

  /** The answer of the person on the host to the new device. */
  decideLink: (approve: boolean) => identity.decideLink(approve),

  /** The answer of the person on the new device to the identity it is offered. */
  confirmJoin: (approve: boolean) => identity.confirmJoin(approve),

  /** Ends the link in progress. */
  cancelLink: () => identity.cancelLink(),
})

/** The calls of the devices of the identity. */
export const createDevicesApi = (identity: DevicesClient) => ({
  /** The devices of the identity. */
  listDevices: () => identity.listDevices(),

  /** Removes a device from the account. */
  revokeDevice: (fingerprint: string) => identity.revokeDevice(fingerprint),
})

/** The calls of the backup of the recovery words this device keeps until then. */
export const createBackupApi = (identity: BackupClient) => ({
  /** The kept words, once the check of the system passed. */
  getWords: () => identity.getWords(),

  /** Makes the backup when the words typed for three positions are right. */
  confirmWords: (answers: readonly WordAnswer[]) => identity.confirmWords(answers),
})
type AccountApi = ReturnType<typeof createAccountApi>
export type LinkApi = ReturnType<typeof createDeviceLinkApi>
export type DevicesApi = ReturnType<typeof createDevicesApi>
type BackupApi = ReturnType<typeof createBackupApi>

/** The calls of the identity of this device, in the four groups the store keeps apart. */
export interface IdentityApi {
  readonly account: AccountApi
  readonly link: LinkApi
  readonly devices: DevicesApi
  readonly backup: BackupApi
}
