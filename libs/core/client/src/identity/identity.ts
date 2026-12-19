/**
 * The account identity of this device: its two fingerprints and the name of the device, the link of
 * a device to the account by a QR code and the devices of the account. No secret key reaches the
 * window; the recovery words and the sheets of a kit cross only in the calls that take them and in the
 * words this device keeps until the backup, which the check of the system guards, and the
 * sheets of a new kit never do: the core saves them as a PDF.
 */
import type { Client } from '@connectrpc/connect'
import {
  ErrorCode as ProtoErrorCode,
  LinkMode as ProtoLinkMode,
  LinkPhase as ProtoLinkPhase,
  LinkReason as ProtoLinkReason,
  LinkRole as ProtoLinkRole,
  type DeviceInfo as ProtoDeviceInfo,
  type IdentityInfo as ProtoIdentityInfo,
  type IdentityService,
  type LinkInfo as ProtoLinkInfo,
} from '@numen/protocol'
import {
  asFailure,
  asValue,
  formatErrorCodeMessage,
  type Failure,
  type Result,
} from '@numen/result'

/** What a person can see of the identity of this device. */
export interface IdentityInfo {
  readonly accountFingerprint: string
  readonly deviceFingerprint: string
  readonly deviceName: string
  readonly deviceAddedAt: string
  readonly isRevoked: boolean
  readonly keyEpoch: number
  /** False while this device keeps the recovery words of an identity whose backup is not made. */
  readonly isBackedUp: boolean
}

/** Why a call of the identity was refused. */
type IdentityErrorCode =
  | 'invalidWords'
  | 'identityExists'
  | 'keyStoreFailed'
  | 'invalidSheets'
  | 'notEnoughSheets'
  | 'otherAccount'
  | 'linkActive'
  | 'noLink'
  | 'linkTextInvalid'
  | 'lastDevice'
  | 'revokeRaced'
  | 'notAllowedThisDevice'
  | 'noIdentity'
  | 'deviceRevoked'
  | 'unknownDevice'
  | 'invalidChainMark'
  | 'chainOutdated'
  | 'restorePending'
  | 'noKeptWords'
  | 'checkFailed'
  | 'failed'

/** A served refusal with the reason the core gives. */
export type IdentityFailure = Failure<IdentityErrorCode>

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

/** One device of the account. */
interface DeviceInfo {
  readonly name: string
  readonly fingerprint: string
  readonly addedAt: string
  readonly isThis: boolean
  readonly isRevoked: boolean
}

type Rpc<Name extends keyof Client<typeof IdentityService>> = Pick<
  Client<typeof IdentityService>,
  Name
>

/** The calls of IdentityService that keep the identity of this device. */
type AccountRpc = Rpc<
  | 'getIdentity'
  | 'generateRecoveryWords'
  | 'createIdentity'
  | 'startRestore'
  | 'deleteIdentity'
  | 'saveRecoveryKit'
  | 'startRestoreFromKit'
>

/** What proves the account when a kit is saved: the 12 words or two sheets of an earlier kit. */
export type KitProof =
  { readonly words: readonly string[] } | { readonly sheets: readonly (readonly string[])[] }

/** The calls of IdentityService that link a device to an account. */
type LinkRpc = Rpc<'startLink' | 'getLink' | 'decideLink' | 'confirmJoin' | 'cancelLink'>

/** The calls of IdentityService that list the devices of the account and revoke one. */
type DevicesRpc = Rpc<'listDevices' | 'revokeDevice'>

/** The calls of IdentityService that create the identity without a person asking and make its backup. */
type BackupRpc = Rpc<'getOrCreateIdentity' | 'getRecoveryWords' | 'confirmRecoveryWords'>

/** The calls of IdentityService the identity is managed through. */
type IdentityRpc = AccountRpc & LinkRpc & DevicesRpc & BackupRpc

/** The word the person wrote for a position of the recovery words, from 1 to 12. */
export interface WordAnswer {
  readonly position: number
  readonly word: string
}

/** The identity of this device. */
export interface AccountClient {
  /** The identity of this device, or undefined when it has none. */
  get(): Promise<Result<IdentityInfo | undefined, IdentityFailure>>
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

/** The identity this device creates at its first use and the backup of its recovery words. */
export interface BackupClient {
  /** The identity of this device, created without showing its words where there is none. */
  getOrCreate(): Promise<Result<IdentityInfo, IdentityFailure>>
  /** The words this device keeps until the backup, once the check of the system passed. */
  getWords(): Promise<Result<readonly string[], IdentityFailure>>
  /** Makes the backup when the three words are right; a wrong word is the failure invalidWords. */
  confirmWords(answers: readonly WordAnswer[]): Promise<Result<undefined, IdentityFailure>>
}

/** The identity of this device, its link, the devices of its account and its backup. */
export interface IdentityClient {
  readonly account: AccountClient
  readonly link: LinkClient
  readonly devices: DevicesClient
  readonly backup: BackupClient
}

const readInfo = (info: ProtoIdentityInfo): IdentityInfo => ({
  accountFingerprint: info.accountFingerprint,
  deviceFingerprint: info.deviceFingerprint,
  deviceName: info.deviceName,
  deviceAddedAt: info.deviceAddedAt,
  isRevoked: info.isRevoked,
  keyEpoch: info.keyEpoch,
  isBackedUp: info.isBackedUp,
})

const ERROR_CODES: Partial<Record<ProtoErrorCode, IdentityErrorCode>> = {
  [ProtoErrorCode.INVALID_WORDS]: 'invalidWords',
  [ProtoErrorCode.ALREADY_EXISTS]: 'identityExists',
  [ProtoErrorCode.KEY_STORE_FAILED]: 'keyStoreFailed',
  [ProtoErrorCode.INVALID_SHEETS]: 'invalidSheets',
  [ProtoErrorCode.NOT_ENOUGH_SHEETS]: 'notEnoughSheets',
  [ProtoErrorCode.OTHER_ACCOUNT]: 'otherAccount',
  [ProtoErrorCode.LINK_ACTIVE]: 'linkActive',
  [ProtoErrorCode.NO_LINK]: 'noLink',
  [ProtoErrorCode.LINK_TEXT_INVALID]: 'linkTextInvalid',
  [ProtoErrorCode.LAST_DEVICE]: 'lastDevice',
  [ProtoErrorCode.REVOKE_RACED]: 'revokeRaced',
  [ProtoErrorCode.NOT_ALLOWED_THIS_DEVICE]: 'notAllowedThisDevice',
  [ProtoErrorCode.NO_IDENTITY]: 'noIdentity',
  [ProtoErrorCode.DEVICE_REVOKED]: 'deviceRevoked',
  [ProtoErrorCode.NOT_FOUND]: 'unknownDevice',
  [ProtoErrorCode.INVALID]: 'invalidChainMark',
  [ProtoErrorCode.CHAIN_OUTDATED]: 'chainOutdated',
  [ProtoErrorCode.CONFLICT]: 'restorePending',
  [ProtoErrorCode.CANCELED]: 'checkFailed',
}

const readErrorCode = (code: ProtoErrorCode): IdentityErrorCode | undefined => {
  if (code === ProtoErrorCode.UNSPECIFIED) return undefined
  return ERROR_CODES[code] ?? 'failed'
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

const readDevice = (device: ProtoDeviceInfo): DeviceInfo => ({
  name: device.name,
  fingerprint: device.fingerprint,
  addedAt: device.addedAt,
  isThis: device.isThis,
  isRevoked: device.isRevoked,
})

interface Refusal {
  error: ProtoErrorCode
  detail: string
}

const readFailure = (answer: Refusal): IdentityFailure | undefined => {
  const error = readErrorCode(answer.error)
  return error === undefined
    ? undefined
    : { error, message: answer.detail || formatErrorCodeMessage(answer.error) }
}

const readAnswer = <T, U>(
  answer: Refusal,
  { value, read, missing }: { value: U | undefined; read: (value: U) => T; missing: string },
): Result<T, IdentityFailure> => {
  const failure = readFailure(answer)
  if (failure !== undefined) {
    return asFailure<IdentityFailure>(failure)
  }
  if (value === undefined) {
    return asFailure<IdentityFailure>({ error: 'keyStoreFailed', message: missing })
  }
  return asValue(read(value))
}

const readStartAnswer = (answer: Refusal): Result<undefined, IdentityFailure> => {
  const failure = readFailure(answer)
  return failure === undefined ? asValue(undefined) : asFailure(failure)
}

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

const createAccountClient = (rpc: AccountRpc): AccountClient => ({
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
})

const createLinkClient = (rpc: LinkRpc): LinkClient => ({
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

const createDevicesClient = (rpc: DevicesRpc): DevicesClient => ({
  listDevices: async () => {
    const answer = await rpc.listDevices({})
    const failure = readFailure(answer)
    return failure === undefined ? asValue(answer.devices.map(readDevice)) : asFailure(failure)
  },
  revokeDevice: async (fingerprint) => readStartAnswer(await rpc.revokeDevice({ fingerprint })),
})

const readWordsFailure = (answer: Refusal): IdentityFailure | undefined =>
  answer.error === ProtoErrorCode.NOT_FOUND
    ? { error: 'noKeptWords', message: answer.detail || formatErrorCodeMessage(answer.error) }
    : readFailure(answer)

const createBackupClient = (rpc: BackupRpc): BackupClient => ({
  getOrCreate: async () => {
    const answer = await rpc.getOrCreateIdentity({})
    return readAnswer(answer, {
      value: answer.identity,
      read: readInfo,
      missing: 'The core returned no identity.',
    })
  },
  getWords: async () => {
    const answer = await rpc.getRecoveryWords({})
    const failure = readWordsFailure(answer)
    return failure === undefined ? asValue([...answer.words]) : asFailure(failure)
  },
  confirmWords: async (answers) =>
    readStartAnswer(
      await rpc.confirmRecoveryWords({
        answers: answers.map(({ position, word }) => ({ position, word })),
      }),
    ),
})

/** The identity managed through an IdentityService client. */
export const createIdentityClient = (rpc: IdentityRpc): IdentityClient => ({
  account: createAccountClient(rpc),
  link: createLinkClient(rpc),
  devices: createDevicesClient(rpc),
  backup: createBackupClient(rpc),
})
