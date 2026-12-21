import { WORDS } from '../words'
import type { PhoneVault, SyncStatus } from './syncedVault'

/** The key of the warning that says sync stopped. */
const NOT_SYNCING_KEY = 'not-syncing'

function getVaultLabel(vault: PhoneVault | undefined): string {
  if (vault === undefined) return WORDS.synced
  if (vault.isPaused) return WORDS.paused
  if (vault.conflictCount > 0 || vault.problem !== '') return WORDS.needsAttention
  return vault.syncing ? WORDS.syncing : WORDS.synced
}

/** The phase of the sync of a vault of the phone, the one it shows by default, in the words of the sync badge of the computer. */
export function getSyncLabel(status: SyncStatus, vault = status.vault): string {
  if (status.items.includes(NOT_SYNCING_KEY)) return WORDS.notSyncing
  if (!status.isReachable) return WORDS.connecting
  return getVaultLabel(vault)
}
