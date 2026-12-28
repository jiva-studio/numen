import { getDateLocale } from '@numen/ui'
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

function formatTime(time: string): string {
  return new Intl.DateTimeFormat(getDateLocale(), { hour: '2-digit', minute: '2-digit' }).format(new Date(time))
}

/**
 * The phase of the sync of a vault of the phone, in the words of the sync badge of the computer. A timed label says when
 * a synced vault last finished, such as "Synced at 09:40".
 */
export function getSyncLabel(vault: PhoneVault, isTimed = false): string {
  if (vault.phase === 'none') return ''
  return isTimed && vault.phase === 'synced' && vault.lastSyncedAt !== ''
    ? t('sync.syncedAt', { time: formatTime(vault.lastSyncedAt) })
    : t(LABELS[vault.phase])
}
