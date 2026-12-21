/**
 * The JSON messages of the Numen Sync plugin read into the types of the slice. The keys are those of
 * plugins/numen-sync/backend/api/api.go; a missing or mistyped field reads as empty.
 */
import type { PhoneVault, RemoteVault, SyncStatus } from '../lib/syncedVault'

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

export const readDifferCount = (answer: unknown): number =>
  readNumber(readFields(answer).differCount)

function readPhoneVault(value: unknown): PhoneVault {
  const vault = readFields(value)
  return {
    id: readText(vault.id),
    state: readState(vault.state),
    syncing: vault.syncing === true,
    conflictCount: readNumber(vault.conflictCount),
    isPaused: typeof vault.pausedDeletions === 'object' && vault.pausedDeletions !== null,
    problem: readText(vault.problem),
    lastSyncedAt: readText(vault.lastSyncedAt),
  }
}

/** A message of WatchStatus, with every vault of the phone and the one whose id is `vaultId`: the vault the phone shows. */
export function readStatusChange(change: unknown, vaultId: string): SyncStatus {
  const fields = readFields(change)
  const status = readFields(fields.status)
  const vaults = readList(fields.vaults).map(readPhoneVault)
  return {
    hasIdentity: status.hasIdentity === true,
    isSyncChosen: status.isSyncChosen === true,
    isReachable: status.isReachable === true,
    items: readList(status.items).map((item) => readText(readFields(item).key)),
    vault: vaults.find((one) => one.id === vaultId),
    vaults,
  }
}
