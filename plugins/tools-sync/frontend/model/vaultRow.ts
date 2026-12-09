import type { PausedDeletions, RemoteVault, Vault } from '../api/vaults'
import { formatCloudSize } from '../lib/cloudSize'
import { formatLastSync } from '../lib/lastSync'
import { WORDS as words } from '../words'

type RowTone = 'ok' | 'warning' | 'alarm'

export type VaultRowKind = 'ok' | 'syncing' | 'off' | 'conflict'

export interface VaultRow {
  readonly id: string
  readonly name: string
  readonly status: string
  readonly tone: RowTone
  readonly kind: VaultRowKind
  readonly qualifier: string
  readonly canResolve: boolean
  readonly pauseId: string
  readonly remoteId: string
  readonly isSynced: boolean
  readonly facts: readonly string[]
  readonly isTransferring: boolean
  readonly progress: number | null
}

const isUnreadable = (vault: Vault): boolean => (vault.problem ?? '') !== ''

const getSyncedLabel = (vault: Vault, now: Date): string => {
  if (vault.lastSyncedAt === '') return ''
  return words.lastSync(formatLastSync(new Date(vault.lastSyncedAt), now))
}

const getPausedQualifier = (paused: PausedDeletions | null | undefined): string => {
  if (paused === null || paused === undefined) return ''
  return paused.direction === 'apply'
    ? words.deletionsPausedApply(paused.count, paused.tracked)
    : words.deletionsPausedSend(paused.count, paused.tracked)
}

const getCloudFacts = (cloud: readonly RemoteVault[], remoteId: string): readonly string[] => {
  const one = cloud.find((vault) => vault.remoteId === remoteId)
  return one === undefined ? [] : [words.sizeInCloud(formatCloudSize(one.sizeBytes))]
}

const getOnDemandFacts = (vault: Vault): readonly string[] => {
  const count = vault.onDemandFiles
  if (count <= 0) return []
  return [words.filesOnDemand(count), words.sizeInCloud(formatCloudSize(vault.totalBytes))]
}

const getDownloadTotal = (vault: Vault): number =>
  Math.max(vault.totalBytes - vault.onDemandBytes, 0)

const getProgress = (synced: number, total: number): number =>
  total > 0 ? Math.min(Math.max(synced / total, 0), 1) : 0

export const getCloudRow = (one: RemoteVault): VaultRow => ({
  id: one.remoteId,
  name: one.name,
  status: words.notSyncing,
  tone: 'warning',
  kind: 'off',
  qualifier: '',
  canResolve: false,
  pauseId: '',
  remoteId: one.remoteId,
  isSynced: false,
  facts: [words.sizeInCloud(formatCloudSize(one.sizeBytes))],
  isTransferring: false,
  progress: null,
})

const getUnreadableRow = (vault: Vault): VaultRow => ({
  id: vault.id,
  name: vault.name,
  status: words.statusProblem,
  tone: 'alarm',
  kind: 'conflict',
  qualifier: words.stateUnreadable,
  canResolve: false,
  pauseId: '',
  remoteId: vault.remoteId,
  isSynced: true,
  facts: [vault.problem ?? ''],
  isTransferring: false,
  progress: null,
})

export const getRow = (
  vault: Vault,
  now: Date,
  isReachable: boolean,
  cloud: readonly RemoteVault[],
): VaultRow => {
  const base = {
    id: vault.id,
    name: vault.name,
    remoteId: vault.remoteId,
    isSynced: true,
    pauseId: vault.pausedDeletions?.id ?? '',
    facts: getCloudFacts(cloud, vault.remoteId),
    isTransferring: false,
    progress: null,
  }
  const paused = getPausedQualifier(vault.pausedDeletions)
  if (paused !== '') {
    return {
      ...base,
      status: words.statusPaused,
      tone: 'warning',
      kind: 'syncing',
      qualifier: paused,
      canResolve: true,
    }
  }
  const synced = getSyncedLabel(vault, now)
  if (vault.conflictCount > 0) {
    const qualifier = words.conflicts(vault.conflictCount)
    const status = words.statusProblem
    return { ...base, status, tone: 'alarm', kind: 'conflict', qualifier, canResolve: false }
  }
  if (isReachable && vault.syncing) {
    const synced = vault.syncedBytes
    const total = getDownloadTotal(vault)
    const qualifier = words.syncProgress(formatCloudSize(synced), formatCloudSize(total))
    const progress = total > 0 ? getProgress(synced, total) : null
    const status = words.statusSyncing
    return {
      ...base,
      status,
      tone: 'warning',
      kind: 'syncing',
      qualifier,
      canResolve: false,
      facts: [],
      isTransferring: true,
      progress,
    }
  }
  const onDemand = getOnDemandFacts(vault)
  const facts = onDemand.length === 0 ? base.facts : onDemand
  const qualifier = synced
  return { ...base, status: '', tone: 'ok', kind: 'ok', qualifier, canResolve: false, facts }
}

/** The rows of the vaults this device syncs, with the vaults whose state could not be read among them. */
export const getVaultRows = (
  vaults: readonly Vault[],
  now: Date,
  isReachable: boolean,
  cloud: readonly RemoteVault[],
): VaultRow[] =>
  vaults
    .filter((vault) => vault.state === 'connected' || isUnreadable(vault))
    .map((vault) =>
      isUnreadable(vault) ? getUnreadableRow(vault) : getRow(vault, now, isReachable, cloud),
    )

/** Whether the vault is one this device can start to sync. */
export const isFreeVault = (vault: Vault): boolean =>
  vault.state === 'notConnected' && !isUnreadable(vault)
