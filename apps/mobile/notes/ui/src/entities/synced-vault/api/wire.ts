/**
 * The JSON messages of the Numen Sync plugin read into the types of the slice. The keys are those of
 * plugins/numen-sync/backend/api/api.go; a missing or mistyped field reads as empty.
 */
import type { SyncedDataEntry } from '../lib/syncedData'
import type { PhoneVault, RemoteVault, SyncPhase, SyncStatus, VaultLink } from '../lib/syncedVault'

type Fields = Readonly<Record<string, unknown>>

const readFields = (value: unknown): Fields => (value instanceof Object ? (value as Fields) : {})

const readList = (value: unknown): readonly unknown[] => (Array.isArray(value) ? value : [])

const readText = (value: unknown): string => (typeof value === 'string' ? value : '')

const readNumber = (value: unknown): number => (typeof value === 'number' ? value : 0)

const VAULT_STATES: readonly PhoneVault['state'][] = [
  'notConnected',
  'connected',
  'copy',
  'received',
]

const readState = (value: unknown): PhoneVault['state'] =>
  VAULT_STATES.find((state) => state === value) ?? 'notConnected'

const SYNC_PHASES: readonly SyncPhase[] = [
  'none',
  'notSyncing',
  'waiting',
  'updatingKey',
  'paused',
  'conflict',
  'syncing',
  'synced',
]

const readPhase = (value: unknown): SyncPhase =>
  SYNC_PHASES.find((phase) => phase === value) ?? 'none'

export function readRemoteVaults(answer: unknown): readonly RemoteVault[] {
  return readList(readFields(answer).vaults).map((value) => {
    const vault = readFields(value)
    return {
      remoteId: readText(vault.remoteId),
      name: readText(vault.name),
      isConnected: vault.isConnected === true,
    }
  })
}

const readTexts = (value: unknown): Readonly<Record<string, string>> =>
  Object.fromEntries(
    Object.entries(readFields(value)).map(([language, text]) => [language, readText(text)]),
  )

export function readSyncedData(answer: unknown): readonly SyncedDataEntry[] {
  return readList(readFields(answer).entries).map((value) => {
    const entry = readFields(value)
    return {
      owner: readText(entry.owner),
      id: readText(entry.id),
      titles: readTexts(entry.titles),
      descriptions: readTexts(entry.descriptions),
      isOn: entry.isOn === true,
    }
  })
}

export const readDifferCount = (answer: unknown): number =>
  readNumber(readFields(answer).differCount)

/** Gives the sentence of a text of Numen Sync, which is a key of its locale files with the values of its placeholders. */
type GetText = (message: string, params: Readonly<Record<string, string>>) => string

function readPhoneVault(value: unknown, getText: GetText): PhoneVault {
  const vault = readFields(value)
  const failure = readText(vault.failure) || readText(vault.problem)
  return {
    id: readText(vault.id),
    state: readState(vault.state),
    phase: readPhase(vault.phase),
    lastSyncedAt: readText(vault.lastSyncedAt),
    failure: failure && getText(failure, readTexts(vault.failureParams)),
  }
}

/** How the vault `vaultId` of an answer of ListVaults stands to the synced vaults, undefined for one it does not list. */
export function readVaultLink(answer: unknown, vaultId: string): VaultLink | undefined {
  const vault = readList(readFields(answer).vaults)
    .map(readFields)
    .find((one) => one.id === vaultId)
  return vault && { state: readState(vault.state), remoteId: readText(vault.remoteId) }
}

/** A message of WatchStatus, with every vault of the phone and the one whose id is `vaultId`: the vault the phone shows. */
export function readStatusChange(change: unknown, vaultId: string, getText: GetText): SyncStatus {
  const fields = readFields(change)
  const status = readFields(fields.status)
  const vaults = readList(fields.vaults).map((vault) => readPhoneVault(vault, getText))
  const stopReason = readText(status.stopReason)
  return {
    hasIdentity: status.hasIdentity === true,
    isSyncChosen: status.isSyncChosen === true,
    stopReason: stopReason && getText(stopReason, readTexts(status.params)),
    vault: vaults.find((one) => one.id === vaultId),
    vaults,
  }
}
