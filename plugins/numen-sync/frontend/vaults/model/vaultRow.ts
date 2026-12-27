import type { PausedDeletions, RemoteVault, SyncPhase, Vault } from '../api/vaults'
import { formatCloudSize } from '../lib/cloudSize'
import { formatLastSync } from '../lib/lastSync'
import { WORDS as words } from '../../words'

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

const isUnreadable = (vault: Vault): boolean => vault.problem !== ''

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

const getCloudFacts = (cloud: readonly RemoteVault[], vault: Vault): readonly string[] => {
  const one = cloud.find((each) => each.remoteId === vault.remoteId)
  return [words.sizeInCloud(formatCloudSize(one?.sizeBytes ?? vault.totalBytes))]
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

interface PhaseLook {
  readonly status: string
  readonly tone: RowTone
  readonly kind: VaultRowKind
}

const SYNCED_LOOK: PhaseLook = { status: '', tone: 'ok', kind: 'ok' }

const PHASE_LOOKS: Readonly<Record<SyncPhase, PhaseLook>> = {
  none: SYNCED_LOOK,
  notSyncing: { status: words.statusNotSyncing, tone: 'warning', kind: 'off' },
  waiting: { status: words.statusWaiting, tone: 'warning', kind: 'off' },
  updatingKey: { status: words.statusUpdatingKey, tone: 'warning', kind: 'syncing' },
  paused: { status: words.statusPaused, tone: 'warning', kind: 'syncing' },
  conflict: { status: words.statusProblem, tone: 'alarm', kind: 'conflict' },
  syncing: { status: words.statusSyncing, tone: 'warning', kind: 'syncing' },
  synced: SYNCED_LOOK,
}

type RowDetail = Pick<VaultRow, 'qualifier' | 'facts' | 'isTransferring' | 'progress'>

const getTransferDetail = (vault: Vault): RowDetail => {
  const synced = vault.syncedBytes
  const total = getDownloadTotal(vault)
  return {
    qualifier: words.syncProgress(formatCloudSize(synced), formatCloudSize(total)),
    facts: [],
    isTransferring: true,
    progress: total > 0 ? getProgress(synced, total) : null,
  }
}

const getRowDetail = (vault: Vault, now: Date, cloud: readonly RemoteVault[]): RowDetail => {
  const still = { isTransferring: false, progress: null }
  if (isUnreadable(vault)) {
    return { ...still, qualifier: words.stateUnreadable, facts: [vault.problem] }
  }
  const facts = getCloudFacts(cloud, vault)
  const paused = getPausedQualifier(vault.pausedDeletions)
  if (paused !== '') return { ...still, qualifier: paused, facts }
  if (vault.conflictCount > 0) {
    return { ...still, qualifier: words.conflicts(vault.conflictCount), facts }
  }
  if (vault.phase === 'syncing') return getTransferDetail(vault)
  const onDemand = getOnDemandFacts(vault)
  return {
    ...still,
    qualifier: getSyncedLabel(vault, now),
    facts: onDemand.length === 0 ? facts : onDemand,
  }
}

const getRow = (vault: Vault, now: Date, cloud: readonly RemoteVault[]): VaultRow => ({
  id: vault.id,
  name: vault.name,
  remoteId: vault.remoteId,
  isSynced: true,
  canResolve: Boolean(vault.pausedDeletions),
  pauseId: vault.pausedDeletions?.id ?? '',
  ...PHASE_LOOKS[vault.phase],
  ...getRowDetail(vault, now, cloud),
})

/** The rows of the vaults this device syncs, with the vaults whose state could not be read among them. */
export const getVaultRows = (
  vaults: readonly Vault[],
  now: Date,
  cloud: readonly RemoteVault[],
): VaultRow[] =>
  vaults
    .filter((vault) => vault.state === 'connected' || isUnreadable(vault))
    .map((vault) => getRow(vault, now, cloud))

/** Whether the vault is one this device can start to sync. */
export const isFreeVault = (vault: Vault): boolean =>
  vault.state === 'notConnected' && !isUnreadable(vault)
