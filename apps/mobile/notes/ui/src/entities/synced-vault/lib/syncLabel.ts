import { WORDS } from '../words'
import type { PhoneVault, SyncPhase } from './syncedVault'

const TIME = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' })

const LABELS: Readonly<Record<SyncPhase, string>> = {
  none: '',
  notSyncing: WORDS.notSyncing,
  waiting: WORDS.connecting,
  updatingKey: WORDS.updatingKey,
  paused: WORDS.paused,
  conflict: WORDS.needsAttention,
  syncing: WORDS.syncing,
  synced: WORDS.synced,
}

/**
 * The phase of the sync of a vault of the phone, in the words of the sync badge of the computer. A timed label says when
 * a synced vault last finished, such as "Synced at 09:40".
 */
export function getSyncLabel(vault: PhoneVault, isTimed = false): string {
  return isTimed && vault.phase === 'synced' && vault.lastSyncedAt !== ''
    ? WORDS.syncedAt(TIME.format(new Date(vault.lastSyncedAt)))
    : LABELS[vault.phase]
}
