import { getDateLocale } from '@numen/ui'
import { formatShortMoment } from '@/shared/lib/shortDate'
import { t, type TextKey } from '@/shared/lib/t'
import type { PhoneVault, SyncPhase } from './syncedVault'

const LABELS: Readonly<Record<Exclude<SyncPhase, 'none'>, TextKey>> = {
  notSyncing: 'sync.notSyncing',
  waiting: 'sync.connecting',
  updatingKey: 'sync.updatingKey',
  paused: 'sync.paused',
  conflict: 'sync.needsAttention',
  syncing: 'sync.syncing',
  synced: 'sync.synced',
}

const formatLastSync = ({ phase, lastSyncedAt }: PhoneVault, now: number): string =>
  phase === 'synced' && lastSyncedAt !== ''
    ? formatShortMoment(Date.parse(lastSyncedAt), now, getDateLocale())
    : ''

/**
 * The phase of the sync of a vault of the phone, in the words of the sync badge of the computer. That of a synced vault
 * says when it last finished, such as "Synced 09:40".
 */
export function getSyncLabel(vault: PhoneVault, now: number): string {
  if (vault.phase === 'none') return ''
  const time = formatLastSync(vault, now)
  return time ? t('sync.syncedAt', { time }) : t(LABELS[vault.phase])
}

/** The label as the value of a row, short enough to leave room for its name: a synced vault shows the time alone. */
export const getSyncValue = (vault: PhoneVault, now: number): string =>
  formatLastSync(vault, now) || getSyncLabel(vault, now)
