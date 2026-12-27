import { shallowRef, type ShallowRef } from 'vue'
import type { StatusChange, SyncPhase, Vault } from '../vaults/api/vaults'

/** The phase and the transfer counts of a synced vault that moves nothing. */
export const NO_TRANSFER = {
  phase: 'synced',
  syncedBytes: 0,
  totalBytes: 0,
  pendingFiles: 0,
  onDemandFiles: 0,
  onDemandBytes: 0,
} as const

/** A status source that answers the vaults and their one phase once, for a device with an identity that chose Numen Sync. */
export const createStatusSource = (
  vaults: readonly Vault[],
  phase: SyncPhase = 'synced',
): { readonly change: ShallowRef<StatusChange | undefined> } => ({
  change: shallowRef<StatusChange | undefined>({
    status: {
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: true,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    },
    phase,
    vaults,
  }),
})
