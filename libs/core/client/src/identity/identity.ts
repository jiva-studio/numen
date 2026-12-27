/**
 * The account identity of this device: its two fingerprints and the name of the device, the link of
 * a device to the account by a QR code and the devices of the account. No secret key reaches the
 * window; the recovery words and the sheets of a kit cross only in the calls that take them and in the
 * words this device keeps until the backup, which the check of the system guards, and the
 * sheets of a new kit never do: the core saves them as a PDF.
 */
import type { Client } from '@connectrpc/connect'
import {
  DeviceRemoval as ProtoDeviceRemoval,
  LinkMode as ProtoLinkMode,
  LinkPhase as ProtoLinkPhase,
  LinkReason as ProtoLinkReason,
  LinkRole as ProtoLinkRole,
  type DeviceInfo as ProtoDeviceInfo,
  type IdentityService,
  type LinkInfo as ProtoLinkInfo,
} from '@numen/protocol'
import { asFailure, asValue, type Result } from '@numen/result'
import {
  type IdentityFailure,
  type IdentityInfo,
  type Refusal,
  readAnswer,
  readFailure,
  readInfo,
  readStartAnswer,
} from './answers'
import { type BackupClient, type BackupRpc, createBackupClient } from './backup'

export type { IdentityFailure, IdentityInfo } from './answers'
export type { BackupClient } from './backup'

/** The device that has the account is the host, a device with none is the joiner. */
type LinkRole = 'host' | 'joiner'

/** The device that shows the QR code, or the one that reads it. */
type LinkMode = 'show' | 'scan'

/** Where the link stands. */
type LinkPhase =
  | 'waitingForChannel'
  | 'waitingForPeer'
  | 'confirmPeer'
  | 'waitingForAccept'
  | 'publishing'
  | 'confirmAccount'
  | 'linked'
  | 'failed'

/** Why a link failed. */
type LinkReason =
  'declined' | 'deviceHasIdentity' | 'staleChain' | 'cancelled' | 'expired' | 'invalid'

/** What the window shows of the link in progress. It holds no key. */
export interface LinkInfo {
  readonly phase: LinkPhase
  readonly mode: LinkMode
  readonly role: LinkRole
  readonly qrText: string
  readonly peerName: string
  readonly peerFingerprint: string
  readonly accountFingerprint: string
  readonly reason: LinkReason | undefined
  readonly deviceName: string
  readonly deviceFingerprint: string
}

/** Where the removal of a device stands until the account server took its revoke: none was asked for, it waits for the plugins
 * that carry it, the server ended the sessions of the device, it is held for the logs the device wrote, or it failed. */
type DeviceRemoval = 'none' | 'pending' | 'signedOut' | 'held' | 'failed'

/** One device of the account. `removalDetail` is the reason of a failed removal; `isAddedWithWords` marks a device the recovery words added. */
interface DeviceInfo {
  readonly name: string
  readonly fingerprint: string
  readonly addedAt: string
  readonly isThis: boolean
  readonly isRevoked: boolean
  readonly removal: DeviceRemoval
  readonly removalDetail: string
  readonly isAddedWithWords: boolean
}

type Rpc<Name extends keyof Client<typeof IdentityService>> = Pick<
  Client<typeof IdentityService>,
  Name
>

/** The calls of IdentityService that keep the identity of this device with its recovery words. */
type WordsAccountRpc = Rpc<
  'getIdentity' | 'generateRecoveryWords' | 'createIdentity' | 'startRestore' | 'deleteIdentity'
>

/** The calls of IdentityService that keep the identity of this device. */
type AccountRpc = WordsAccountRpc & Rpc<'watchIdentity' | 'saveRecoveryKit' | 'startRestoreFromKit'>

/** What proves the account when a kit is saved: the 12 words or two sheets of an earlier kit. */
export type KitProof =
  { readonly words: readonly string[] } | { readonly sheets: readonly (readonly string[])[] }

/** The calls of IdentityService that link a device to an account. */
type LinkRpc = Rpc<'startLink' | 'getLink' | 'decideLink' | 'confirmJoin' | 'cancelLink'>

/** The calls of IdentityService that list the devices of the account and revoke one. */
type DevicesRpc = Rpc<'listDevices' | 'revokeDevice'>

/** The calls of IdentityService the identity is managed through. */
type IdentityRpc = AccountRpc & LinkRpc & DevicesRpc & BackupRpc

/** The identity of this device. */
export interface AccountClient {
  /** The identity of this device, or undefined when it has none. */
  get(): Promise<Result<IdentityInfo | undefined, IdentityFailure>>
  /** Yields when the identity of this device may have changed: once when the stream opens and after each change, until `signal` aborts. */
  watch(signal: AbortSignal): AsyncGenerator<void>
  generateWords(): Promise<readonly string[]>
  create(words: readonly string[]): Promise<Result<IdentityInfo, IdentityFailure>>
  /**
   * Starts to restore the account of the words; the identity exists once the core has completed it. `isUnmarkedConfirmed` is the person's
   * confirmation to restore with no chain mark of a recovery kit to check the sync server against. `isUnsavedReplaced` lets the restore
   * take the place of an identity of this device whose backup is not made.
   */
  startRestore(
    words: readonly string[],
    isUnmarkedConfirmed: boolean,
    isUnsavedReplaced?: boolean,
  ): Promise<Result<undefined, IdentityFailure>>
  delete(): Promise<void>
  /**
   * Makes a new kit of three sheets once the proof fits the account of this device and saves it as a
   * PDF where the person chooses. True when it was saved, false when the person chose no file. Without
   * a proof the words this device keeps until the backup prove the account, after the check of the system.
   */
  saveKit(proof?: KitProof): Promise<Result<boolean, IdentityFailure>>
  /** Starts to restore the account of two sheets of a kit, like startRestore does for the words. */
  startRestoreFromKit(
    sheets: readonly (readonly string[])[],
    isUnmarkedConfirmed: boolean,
    isUnsavedReplaced?: boolean,
  ): Promise<Result<undefined, IdentityFailure>>
}

/** The identity of this device, for a window with no recovery kit that does not follow its changes. */
type WordsAccountClient = Omit<AccountClient, 'watch' | 'saveKit' | 'startRestoreFromKit'>

/** The link of this device to an account. */
export interface LinkClient {
  /** Starts a link; scannedText is the text of the QR code in mode scan. */
  startLink(
    role: LinkRole,
    mode: LinkMode,
    scannedText: string,
  ): Promise<Result<LinkInfo, IdentityFailure>>
  /** The link in progress; the failure noLink when there is none. */
  getLink(): Promise<Result<LinkInfo, IdentityFailure>>
  /** The answer of the person on the host to the new device. */
  decideLink(approve: boolean): Promise<Result<undefined, IdentityFailure>>
  /** The answer of the person on the new device to the account it is offered. */
  confirmJoin(approve: boolean): Promise<Result<undefined, IdentityFailure>>
  cancelLink(): Promise<Result<undefined, IdentityFailure>>
}

/** The devices of the account. */
export interface DevicesClient {
  /** The devices of the account: the active ones, then the revoked ones. */
  listDevices(): Promise<Result<readonly DeviceInfo[], IdentityFailure>>
  revokeDevice(fingerprint: string): Promise<Result<undefined, IdentityFailure>>
}

/** The identity of this device, its link, the devices of its account and its backup. */
export interface IdentityClient {
  readonly account: AccountClient
  readonly link: LinkClient
  readonly devices: DevicesClient
  readonly backup: BackupClient
}

const PHASES: Partial<Record<ProtoLinkPhase, LinkPhase>> = {
  [ProtoLinkPhase.WAITING_FOR_CHANNEL]: 'waitingForChannel',
  [ProtoLinkPhase.WAITING_FOR_PEER]: 'waitingForPeer',
  [ProtoLinkPhase.CONFIRM_PEER]: 'confirmPeer',
  [ProtoLinkPhase.WAITING_FOR_ACCEPT]: 'waitingForAccept',
  [ProtoLinkPhase.PUBLISHING]: 'publishing',
  [ProtoLinkPhase.CONFIRM_ACCOUNT]: 'confirmAccount',
  [ProtoLinkPhase.LINKED]: 'linked',
}

const readPhase = (phase: ProtoLinkPhase): LinkPhase => PHASES[phase] ?? 'failed'

const readReason = (reason: ProtoLinkReason): LinkReason | undefined => {
  switch (reason) {
    case ProtoLinkReason.UNSPECIFIED:
      return undefined
    case ProtoLinkReason.DECLINED:
      return 'declined'
    case ProtoLinkReason.DEVICE_HAS_IDENTITY:
      return 'deviceHasIdentity'
    case ProtoLinkReason.STALE_CHAIN:
      return 'staleChain'
    case ProtoLinkReason.CANCELED:
      return 'cancelled'
    case ProtoLinkReason.EXPIRED:
      return 'expired'
    case ProtoLinkReason.INVALID:
      return 'invalid'
  }
}

const readLink = (link: ProtoLinkInfo): LinkInfo => ({
  phase: readPhase(link.phase),
  mode: link.mode === ProtoLinkMode.SCAN ? 'scan' : 'show',
  role: link.role === ProtoLinkRole.HOST ? 'host' : 'joiner',
  qrText: link.qrText,
  peerName: link.peerName,
  peerFingerprint: link.peerFingerprint,
  accountFingerprint: link.accountFingerprint,
  reason: readReason(link.reason),
  deviceName: link.deviceName,
  deviceFingerprint: link.deviceFingerprint,
})

const REMOVALS: Partial<Record<ProtoDeviceRemoval, DeviceRemoval>> = {
  [ProtoDeviceRemoval.PENDING]: 'pending',
  [ProtoDeviceRemoval.SIGNED_OUT]: 'signedOut',
  [ProtoDeviceRemoval.HELD]: 'held',
  [ProtoDeviceRemoval.FAILED]: 'failed',
}

const readDevice = (device: ProtoDeviceInfo): DeviceInfo => ({
  name: device.name,
  fingerprint: device.fingerprint,
  addedAt: device.addedAt,
  isThis: device.isThis,
  isRevoked: device.isRevoked,
  removal: REMOVALS[device.removal] ?? 'none',
  removalDetail: device.removalDetail,
  isAddedWithWords: device.isAddedWithWords,
})

const writeSheets = (sheets: readonly (readonly string[])[]) =>
  sheets.map((words) => ({ words: [...words] }))

const writeProof = (proof: KitProof | undefined) => {
  if (proof === undefined) return { case: undefined }
  return 'words' in proof
    ? { case: 'words' as const, value: { words: [...proof.words] } }
    : { case: 'sheets' as const, value: { sheets: writeSheets(proof.sheets) } }
}

const readLinkAnswer = (
  answer: Refusal & { link?: ProtoLinkInfo | undefined },
): Result<LinkInfo, IdentityFailure> => {
  const failure = readFailure(answer)
  if (failure !== undefined) {
    return asFailure(failure)
  }
  if (answer.link === undefined) {
    return asFailure({ error: 'noLink', message: 'The core returned no link.' })
  }
  return asValue(readLink(answer.link))
}

export const createWordsAccountClient = (rpc: WordsAccountRpc): WordsAccountClient => ({
  get: async () => {
    const answer = await rpc.getIdentity({})
    const failure = readFailure(answer)
    if (failure !== undefined) {
      return asFailure(failure)
    }
    return asValue(answer.identity === undefined ? undefined : readInfo(answer.identity))
  },
  generateWords: async () => [...(await rpc.generateRecoveryWords({})).words],
  create: async (words) => {
    const answer = await rpc.createIdentity({ words: [...words] })
    return readAnswer(answer, {
      value: answer.identity,
      read: readInfo,
      missing: 'The core returned no identity.',
    })
  },
  startRestore: async (words, isUnmarkedConfirmed, isUnsavedReplaced = false) =>
    readStartAnswer(
      await rpc.startRestore({
        words: [...words],
        confirmUnmarked: isUnmarkedConfirmed,
        replaceUnsavedIdentity: isUnsavedReplaced,
      }),
    ),
  delete: async () => {
    await rpc.deleteIdentity({})
  },
})

const createAccountClient = (rpc: AccountRpc): AccountClient => {
  const words = createWordsAccountClient(rpc)
  return {
    get: words.get,
    generateWords: words.generateWords,
    create: words.create,
    startRestore: words.startRestore,
    delete: words.delete,
    watch: async function* (signal: AbortSignal): AsyncGenerator<void> {
      for await (const update of rpc.watchIdentity({}, { signal })) {
        if (update.isChanged) yield
      }
    },
    saveKit: async (proof) => {
      const answer = await rpc.saveRecoveryKit({ proof: writeProof(proof) })
      const failure = readFailure(answer)
      return failure === undefined ? asValue(answer.isSaved) : asFailure(failure)
    },
    startRestoreFromKit: async (sheets, isUnmarkedConfirmed, isUnsavedReplaced = false) =>
      readStartAnswer(
        await rpc.startRestoreFromKit({
          sheets: writeSheets(sheets),
          confirmUnmarked: isUnmarkedConfirmed,
          replaceUnsavedIdentity: isUnsavedReplaced,
        }),
      ),
  }
}

export const createLinkClient = (rpc: LinkRpc): LinkClient => ({
  startLink: async (role, mode, scannedText) =>
    readLinkAnswer(
      await rpc.startLink({
        role: role === 'host' ? ProtoLinkRole.HOST : ProtoLinkRole.JOINER,
        mode: mode === 'scan' ? ProtoLinkMode.SCAN : ProtoLinkMode.SHOW,
        scannedText,
      }),
    ),
  getLink: async () => readLinkAnswer(await rpc.getLink({})),
  decideLink: async (approve) => readStartAnswer(await rpc.decideLink({ approve })),
  confirmJoin: async (approve) => readStartAnswer(await rpc.confirmJoin({ approve })),
  cancelLink: async () => readStartAnswer(await rpc.cancelLink({})),
})

export const createDevicesClient = (rpc: DevicesRpc): DevicesClient => ({
  listDevices: async () => {
    const answer = await rpc.listDevices({})
    const failure = readFailure(answer)
    return failure === undefined ? asValue(answer.devices.map(readDevice)) : asFailure(failure)
  },
  revokeDevice: async (fingerprint) => readStartAnswer(await rpc.revokeDevice({ fingerprint })),
})

/** The identity managed through an IdentityService client. */
export const createIdentityClient = (rpc: IdentityRpc): IdentityClient => ({
  account: createAccountClient(rpc),
  link: createLinkClient(rpc),
  devices: createDevicesClient(rpc),
  backup: createBackupClient(rpc),
})
