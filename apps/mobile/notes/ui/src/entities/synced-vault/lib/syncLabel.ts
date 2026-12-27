import { WORDS } from '../words'
import type { PhoneVault, SyncStatus } from './syncedVault'

/** The key of the warning that says sync stopped. */
const NOT_SYNCING_KEY = 'not-syncing'

/** The key of the warning that says changes wait for a new key. */
const UPDATING_KEY_KEY = 'updating-key'

const TIME = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' })

function getSyncedLabel(vault: PhoneVault | undefined, isTimed: boolean): string {
  if (!isTimed || vault === undefined || vault.lastSyncedAt === '') return WORDS.synced
  return WORDS.syncedAt(TIME.format(new Date(vault.lastSyncedAt)))
}

function getVaultLabel(vault: PhoneVault | undefined, isTimed: boolean): string {
  if (vault?.isPaused === true) return WORDS.paused
  if (vault !== undefined && (vault.conflictCount > 0 || vault.problem !== '')) return WORDS.needsAttention
  return vault?.syncing === true ? WORDS.syncing : getSyncedLabel(vault, isTimed)
}

/**
 * The phase of the sync of a vault of the phone, the one it shows by default, in the words of the sync badge of the
 * computer. A timed label says when a synced vault last finished, such as "Synced at 09:40".
 */
export function getSyncLabel(status: SyncStatus, vault = status.vault, isTimed = false): string {
  if (status.items.includes(NOT_SYNCING_KEY)) return WORDS.notSyncing
  if (!status.isReachable) return WORDS.connecting
  if (status.items.includes(UPDATING_KEY_KEY)) return WORDS.updatingKey
  return getVaultLabel(vault, isTimed)
}
