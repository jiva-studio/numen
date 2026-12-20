/**
 * The calls of the identity: reading it, making recovery words, creating it from them, restoring it
 * from them or from the sheets of a recovery kit, saving a new kit as a PDF, and deleting it from this
 * device; the link of a device; the devices of the identity.
 */
import type {
  AccountClient,
  BackupClient,
  DevicesClient,
  IdentityClient,
  LinkClient,
} from '@numen/core-client'
import { ReportedError, type Result } from '@numen/result'
import type {
  IdentityFailure,
  IdentityInfo,
  KitProof,
  LinkMode,
  LinkRole,
  WordAnswer,
} from '../lib/types'
import { IDENTITY_WORDS } from '../words'

/** The core ended the restore because the server holds an older chain than the kit names, or none. */
export class RestoreChainOutdatedError extends ReportedError {}

/** The calls that keep the identity of this device. */
const createAccountApi = (identity: AccountClient) => ({
  /** The identity of this device, or undefined when it has none. */
  getIdentity: async (): Promise<IdentityInfo | undefined> => {
    const found = await identity.get()
    if (!found.ok) throw new Error(found.error.message)
    return found.value === undefined ? undefined : { ...found.value }
  },

  /** The identity of this device while a restore runs; throws `RestoreChainOutdatedError` once the core ended the restore as outdated. */
  getRestoredIdentity: async (): Promise<IdentityInfo | undefined> => {
    const found = await identity.get()
    if (!found.ok) {
      if (found.error.error === 'chainOutdated') {
        throw new RestoreChainOutdatedError(IDENTITY_WORDS.chainOutdated)
      }
      throw new Error(found.error.message)
    }
    return found.value === undefined ? undefined : { ...found.value }
  },

  /** Twelve new recovery words; the core keeps none of them. */
  generateWords: (): Promise<readonly string[]> => identity.generateWords(),

  /** Keeps an identity on this device for the twelve `words`. */
  createIdentity: (words: readonly string[]): Promise<Result<IdentityInfo, IdentityFailure>> =>
    identity.create(words),

  /** Starts to restore the cloud data of the twelve `words`; the core completes it in the background. */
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

  /** Starts to restore the cloud data of two `sheets` of a kit; the core completes it in the background. */
  startRestoreFromKit: (
    sheets: readonly (readonly string[])[],
    isUnmarkedConfirmed: boolean,
    isUnsavedReplaced = false,
  ): Promise<Result<undefined, IdentityFailure>> =>
    identity.startRestoreFromKit(sheets, isUnmarkedConfirmed, isUnsavedReplaced),
})

/** The changes of the identity of this device that the core reports. */
const createIdentityChangesApi = (identity: Pick<AccountClient, 'watch'>) => ({
  /** Yields when the identity of this device may have changed, until `signal` aborts. */
  watchIdentity: (signal: AbortSignal): AsyncGenerator<void> => identity.watch(signal),
})

/** The calls of a link of this device to an account. */
const createDeviceLinkApi = (identity: LinkClient) => ({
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
const createDevicesApi = (identity: DevicesClient) => ({
  /** The devices of the identity. */
  listDevices: () => identity.listDevices(),

  /** Removes a device from the account. */
  revokeDevice: (fingerprint: string) => identity.revokeDevice(fingerprint),
})

/** The calls of the backup of the recovery words this device keeps until then. */
const createBackupApi = (identity: BackupClient) => ({
  /** The kept words, once the check of the system passed. */
  getWords: () => identity.getWords(),

  /** Makes the backup when the words typed for three positions are right. */
  confirmWords: (answers: readonly WordAnswer[]) => identity.confirmWords(answers),
})
type AccountApi = ReturnType<typeof createAccountApi>
export type LinkApi = ReturnType<typeof createDeviceLinkApi>
export type DevicesApi = ReturnType<typeof createDevicesApi>
type BackupApi = ReturnType<typeof createBackupApi>
type ChangesApi = ReturnType<typeof createIdentityChangesApi>

/** The calls of the identity of this device, in the five groups the store keeps apart. */
export interface IdentityApi {
  readonly account: AccountApi
  readonly link: LinkApi
  readonly devices: DevicesApi
  readonly backup: BackupApi
  readonly changes: ChangesApi
}

/** The calls of the identity over the identity client of the core. */
export const createIdentityApi = (client: IdentityClient): IdentityApi => ({
  account: createAccountApi(client.account),
  link: createDeviceLinkApi(client.link),
  devices: createDevicesApi(client.devices),
  backup: createBackupApi(client.backup),
  changes: createIdentityChangesApi(client.account),
})
