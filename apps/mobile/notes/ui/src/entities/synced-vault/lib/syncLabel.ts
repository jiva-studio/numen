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
 * The phase of the sync of a vault of the phone as the value of a row, in the words of the sync badge of the computer. A
 * synced vault shows when it last finished, such as "09:40".
 */
export function getSyncValue(vault: PhoneVault, now: number): string {
  if (vault.phase === 'none') return ''
  return formatLastSync(vault, now) || t(LABELS[vault.phase])
}
