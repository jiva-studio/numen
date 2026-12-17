import { ref, shallowRef } from 'vue'
import { asValue, type Result } from '@numen/result'
import type { SyncedVault, Vault, VaultApi } from '@/entities/vault'
import { WORDS } from '../words'

/**
 * The vaults of the phone and the synced vaults of the identity that are not on the phone yet, which `load` lists.
 * Opening one, making a new one and making one of a synced vault each end with the vault the core opened passed to
 * `onOpen`. One runs at a time; a failure is `problem`, and the vault the phone shows stays as it was.
 */
export function useVaultSwitch(api: VaultApi, onOpen: (vault: Vault) => void) {
  const vaults = shallowRef<readonly Vault[]>([])
  const synced = shallowRef<readonly SyncedVault[]>([])
  const problem = ref('')
  const isBusy = ref(false)

  async function load(): Promise<void> {
    const [listed, offered] = await Promise.all([api.listVaults(), api.listSyncedVaults()])
    vaults.value = listed.ok ? listed.value : []
    problem.value = listed.ok ? '' : listed.error
    // Without an identity Numen Sync does not run and refuses to list; the phone then has no synced vault to offer.
    synced.value = offered.ok ? offered.value : []
  }

  async function openMade(make: () => Promise<Result<string, string>>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    problem.value = ''
    try {
      const made = await make()
      const opened = made.ok ? await api.openVault(made.value) : made
      const shown = opened.ok ? await api.getOpenVault() : opened
      if (!shown.ok) {
        problem.value = shown.error
        return
      }
      onOpen(shown.value)
    } finally {
      isBusy.value = false
    }
  }

  return {
    vaults,
    synced,
    problem,
    isBusy,
    load,
    open: (id: string) => openMade(() => Promise.resolve(asValue(id))),
    create: () => openMade(() => api.createVault(WORDS.newVaultName)),
    openSynced: (vault: SyncedVault) => openMade(() => api.createSyncedVault(vault)),
  }
}
