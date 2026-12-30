import type { SyncStatus } from './syncedVault'

/**
 * How far the first download of a vault is. `unknown` holds until Numen Sync tells it, `failed` has the `reason` the last
 * attempt gave, and `ended` is also a vault that does not sync.
 */
export interface FirstDownload {
  readonly state: 'unknown' | 'running' | 'failed' | 'ended'
  readonly reason: string
}

export const UNKNOWN_DOWNLOAD: FirstDownload = { state: 'unknown', reason: '' }
export const ENDED_DOWNLOAD: FirstDownload = { state: 'ended', reason: '' }

/**
 * How far the first download of the vault the phone shows is. A vault that waits for its new key was downloaded, for
 * Numen Sync looks for the key after it.
 */
export function getFirstDownload({ vault, stopReason }: SyncStatus): FirstDownload {
  if (vault?.state !== 'connected' && vault?.state !== 'received') return ENDED_DOWNLOAD
  if (vault.lastSyncedAt !== '' || vault.phase === 'updatingKey') return ENDED_DOWNLOAD
  const reason = stopReason || vault.failure
  return { state: reason === '' ? 'running' : 'failed', reason }
}
