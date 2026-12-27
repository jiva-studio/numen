import { shallowRef, type ShallowRef } from 'vue'
import type { RemoteVault, StatusChange, SyncPhase, Vault } from '../vaults/api/vaults'

/** The phase and the transfer counts of a synced vault that moves nothing. */
export const NO_TRANSFER = {
  phase: 'synced',
  syncedBytes: 0,
  totalBytes: 0,
  pendingFiles: 0,
  onDemandFiles: 0,
  onDemandBytes: 0,
} as const

/** The vaults of the cloud: one already on this device, and one that is not. */
export const CLOUD_VAULTS: RemoteVault[] = [
  { remoteId: 'aa11', name: 'Work', isConnected: true, sizeBytes: 1_048_576 },
  { remoteId: 'bb22', name: 'Recipes', isConnected: false, sizeBytes: 3_670_016 },
]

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
