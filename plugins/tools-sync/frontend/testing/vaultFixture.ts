import { shallowRef, type ShallowRef } from 'vue'
import type { StatusChange, Vault } from '../vaults/api/vaults'

/** The transfer counts of a vault that moves nothing, which the core always sends. */
export const NO_TRANSFER = {
  syncing: false,
  syncedBytes: 0,
  totalBytes: 0,
  pendingFiles: 0,
  onDemandFiles: 0,
  onDemandBytes: 0,
} as const

/** A status source that answers the vaults once, for a device with an identity that chose Numen Sync. */
export const createStatusSource = (
  vaults: readonly Vault[],
): { readonly change: ShallowRef<StatusChange | undefined> } => ({
  change: shallowRef<StatusChange | undefined>({
    status: {
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: true,
      items: [],
      subscriptionChanges: 0,
      catalogChanges: 0,
    },
    vaults,
  }),
})
