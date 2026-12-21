import { ref, shallowRef } from 'vue'
import type { IdentityApi } from '@/entities/identity'
import type { SyncedVault, Vault, VaultApi } from '@/entities/vault'

export function useVaultListing(api: VaultApi, identity: IdentityApi) {
  const vaults = shallowRef<readonly Vault[]>([])
  const synced = shallowRef<readonly SyncedVault[]>([])
  const syncingIds = shallowRef<readonly string[]>([])
  const isLinked = ref<boolean | null>(null)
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
      isLinked.value = found.value !== undefined
      if (!isLinked.value) {
        syncProblem.value = ''
        synced.value = []
        syncingIds.value = []
        return
      }
      const offered = await api.listSyncedVaults()
      syncProblem.value = offered.ok ? '' : offered.error
      if (offered.ok) {
        synced.value = offered.value.away
        syncingIds.value = offered.value.syncingIds
      }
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
    syncingIds,
    isLinked,
    localProblem,
    syncProblem,
    isLoadingLocal,
    isLoadingSync,
    load,
  }
}
