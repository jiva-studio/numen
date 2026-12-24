import { ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { getListingProblem } from '@/entities/synced-vault'
import type { SyncedVaults, Vault, VaultApi } from '@/entities/vault'

const NONE_SYNCED: SyncedVaults = { away: [], syncingIds: [] }

export function useVaultListing(api: VaultApi, identity: IdentityApi) {
  const vaults = shallowRef<readonly Vault[]>([])
  const synced = shallowRef<SyncedVaults>(NONE_SYNCED)
  const phoneIdentity = shallowRef<PhoneIdentity | undefined | null>(null)
  const localProblem = ref('')
  const syncProblem = ref('')
  const isLoadingLocal = ref(true)
  const isLoadingSync = ref(true)
  let localRequest: Promise<void> | undefined
  let syncRequest: Promise<void> | undefined

  async function listLocalVaults(): Promise<void> {
    isLoadingLocal.value = true
    try {
      const listed = await api.listVaults()
      localProblem.value = listed.ok ? '' : listed.error
      if (listed.ok) vaults.value = listed.value
    } finally {
      isLoadingLocal.value = false
    }
  }

  async function listSyncedVaults(): Promise<void> {
    isLoadingSync.value = true
    try {
      const found = await identity.getIdentity()
      if (!found.ok) {
        syncProblem.value = found.error
        return
      }
      phoneIdentity.value = found.value
      if (found.value === undefined) {
        syncProblem.value = ''
        synced.value = NONE_SYNCED
        return
      }
      const offered = await api.listSyncedVaults()
      syncProblem.value = offered.ok ? '' : getListingProblem(offered.error)
      if (offered.ok) synced.value = offered.value
    } finally {
      isLoadingSync.value = false
    }
  }

  async function load(): Promise<void> {
    localRequest ??= listLocalVaults().finally(() => {
      localRequest = undefined
    })
    syncRequest ??= listSyncedVaults().finally(() => {
      syncRequest = undefined
    })
    await Promise.all([localRequest, syncRequest])
  }

  return {
    vaults,
    synced,
    phoneIdentity,
    localProblem,
    syncProblem,
    isLoadingLocal,
    isLoadingSync,
    load,
  }
}
