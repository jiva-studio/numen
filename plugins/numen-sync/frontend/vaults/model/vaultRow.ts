import { formatBytes } from '@numen/ui'
import type { PausedDeletions, RemoteVault, SyncPhase, Vault } from '../api/vaults'
import { formatLastSync } from '../lib/lastSync'
import { getErrorText, t } from '../../lib/t'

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
  return t('lastSync.text', { when: formatLastSync(new Date(vault.lastSyncedAt), now) })
}

const getPausedQualifier = (paused: PausedDeletions | null | undefined): string => {
  if (paused === null || paused === undefined) return ''
  const files = { count: paused.count, total: paused.tracked }
  return paused.direction === 'apply'
    ? t('vaults.removedElsewhere', files)
    : t('vaults.removedHere', files)
}

const getSizeFact = (bytes: number): string => t('vaults.sizeInCloud', { size: formatBytes(bytes) })

const getCloudFacts = (cloud: readonly RemoteVault[], vault: Vault): readonly string[] => {
  const one = cloud.find((each) => each.remoteId === vault.remoteId)
  return [getSizeFact(one?.sizeBytes ?? vault.totalBytes)]
}

const getOnDemandFacts = (vault: Vault): readonly string[] => {
  const count = vault.onDemandFiles
  if (count <= 0) return []
  return [t('vaults.filesOnDemand', { count }), getSizeFact(vault.totalBytes)]
}

const getDownloadTotal = (vault: Vault): number =>
  Math.max(vault.totalBytes - vault.onDemandBytes, 0)

const getProgress = (synced: number, total: number): number =>
  total > 0 ? Math.min(Math.max(synced / total, 0), 1) : 0

export const getCloudRow = (one: RemoteVault): VaultRow => ({
  id: one.remoteId,
  name: one.name,
  status: t('status.notSyncing'),
  tone: 'warning',
  kind: 'off',
  qualifier: '',
  canResolve: false,
  pauseId: '',
  remoteId: one.remoteId,
  isSynced: false,
  facts: [getSizeFact(one.sizeBytes)],
  isTransferring: false,
  progress: null,
})

interface PhaseLook {
  readonly statusKey?: Parameters<typeof t>[0]
  readonly tone: RowTone
  readonly kind: VaultRowKind
}

const SYNCED_LOOK: PhaseLook = { tone: 'ok', kind: 'ok' }

const PHASE_LOOKS: Readonly<Record<SyncPhase, PhaseLook>> = {
  none: SYNCED_LOOK,
  notSyncing: { statusKey: 'status.notSyncing', tone: 'warning', kind: 'off' },
  waiting: { statusKey: 'status.waiting', tone: 'warning', kind: 'off' },
  updatingKey: { statusKey: 'status.updatingKey', tone: 'warning', kind: 'syncing' },
  paused: { statusKey: 'status.paused', tone: 'warning', kind: 'syncing' },
  conflict: { statusKey: 'status.problem', tone: 'alarm', kind: 'conflict' },
  syncing: { statusKey: 'status.syncing', tone: 'warning', kind: 'syncing' },
  synced: SYNCED_LOOK,
}

type RowDetail = Pick<VaultRow, 'qualifier' | 'facts' | 'isTransferring' | 'progress'>

const getTransferDetail = (vault: Vault): RowDetail => {
  const synced = vault.syncedBytes
  const total = getDownloadTotal(vault)
  return {
    qualifier: t('vaults.progress', {
      synced: formatBytes(synced),
      total: formatBytes(total),
    }),
    facts: [],
    isTransferring: true,
    progress: total > 0 ? getProgress(synced, total) : null,
  }
}

const getRowDetail = (vault: Vault, now: Date, cloud: readonly RemoteVault[]): RowDetail => {
  const still = { isTransferring: false, progress: null }
  if (isUnreadable(vault)) {
    const problem = getErrorText({ message: vault.problem, params: {} })
    return { ...still, qualifier: t('vaults.stateUnreadable'), facts: [problem] }
  }
  const facts = getCloudFacts(cloud, vault)
  const paused = getPausedQualifier(vault.pausedDeletions)
  if (paused !== '') return { ...still, qualifier: paused, facts }
  if (vault.conflictCount > 0) {
    return { ...still, qualifier: t('vaults.conflicts', { count: vault.conflictCount }), facts }
  }
  if (vault.phase === 'syncing') return getTransferDetail(vault)
  const onDemand = getOnDemandFacts(vault)
  return {
    ...still,
    qualifier: getSyncedLabel(vault, now),
    facts: onDemand.length === 0 ? facts : onDemand,
  }
}

const getRow = (vault: Vault, now: Date, cloud: readonly RemoteVault[]): VaultRow => {
  const { statusKey, tone, kind } = PHASE_LOOKS[vault.phase]
  return {
    id: vault.id,
    name: vault.name,
    remoteId: vault.remoteId,
    isSynced: true,
    canResolve: Boolean(vault.pausedDeletions),
    pauseId: vault.pausedDeletions?.id ?? '',
    status: statusKey === undefined ? '' : t(statusKey),
    tone,
    kind,
    ...getRowDetail(vault, now, cloud),
  }
}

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
