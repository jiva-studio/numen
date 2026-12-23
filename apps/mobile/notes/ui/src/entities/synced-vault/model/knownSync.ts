import { shallowRef, type ShallowRef } from 'vue'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'
import type { RemoteVault, SyncStatus } from '../lib/syncedVault'

/** What Numen Sync said last: the status of the vaults, of which the open one is one, and the synced vaults of the account. */
export interface KnownSync {
  readonly status: ShallowRef<SyncStatus | undefined>
  readonly remote: KnownValue<readonly RemoteVault[]>
}

export const createKnownSync = (): KnownSync => ({
  status: shallowRef(),
  remote: createKnownValue<readonly RemoteVault[]>([]),
})
