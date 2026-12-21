import { WORDS } from '../words'
import type { SyncStatus } from './syncedVault'

/** The key of the warning that says sync stopped. */
const NOT_SYNCING_KEY = 'not-syncing'

/** The phase of the sync of a vault of the phone, the one it shows by default, in the words of the sync badge of the computer. */
export function getSyncLabel(status: SyncStatus, vault = status.vault): string {
  if (status.items.includes(NOT_SYNCING_KEY)) return WORDS.notSyncing
  if (!status.isReachable) return WORDS.connecting
  if (vault?.isPaused === true) return WORDS.paused
  if (vault !== undefined && (vault.conflictCount > 0 || vault.problem !== ''))
    return WORDS.needsAttention
  return vault?.syncing === true ? WORDS.syncing : WORDS.synced
}
