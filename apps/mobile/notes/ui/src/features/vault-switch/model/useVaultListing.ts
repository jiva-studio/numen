import { ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import type { SyncedVaults, Vault, VaultApi } from '@/entities/vault'
import { logFailure } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'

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
        api.clearSyncedVaults?.()
        synced.value = NONE_SYNCED
        syncProblem.value = found.error
        return
      }
      phoneIdentity.value = found.value
      if (found.value === undefined) {
        api.clearSyncedVaults?.()
        syncProblem.value = ''
        synced.value = NONE_SYNCED
        return
      }
      const account = JSON.stringify([
        found.value.accountFingerprint,
        found.value.deviceFingerprint,
      ])
      synced.value = api.getKnownSyncedVaults?.(account) ?? NONE_SYNCED
      const offered = await api.listSyncedVaults(account)
      if (offered.ok) synced.value = offered.value
      else {
        synced.value = api.getKnownSyncedVaults?.(account) ?? NONE_SYNCED
        logFailure(offered.error)
      }
      syncProblem.value = offered.ok ? '' : t('problems.syncProblemReason')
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
