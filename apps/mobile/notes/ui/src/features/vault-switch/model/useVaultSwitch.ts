import { ref, shallowRef } from 'vue'
import { asValue, type Result } from '@numen/result'
import type { IdentityApi } from '@/entities/identity'
import type { SyncedVault, Vault, VaultApi } from '@/entities/vault'
import { findVaultChoice } from '../lib/sections'
import { WORDS } from '../words'

/**
 * The vaults of the phone and the synced vaults of the identity that are not on the phone yet, which `load` lists,
 * and `isLinked`: whether the phone has an identity, so Numen Sync runs, and null until the identity is read.
 * Choosing one opens it, or makes it on the phone first when it is a synced vault, and making a new one opens it;
 * each ends with the vault the core opened passed to `onOpen`. One runs at a time; a failure is `problem`, and the
 * vault the phone shows stays as it was.
 */
export function useVaultSwitch(
  api: VaultApi,
  identity: IdentityApi,
  onOpen: (vault: Vault) => void,
) {
  const vaults = shallowRef<readonly Vault[]>([])
  const synced = shallowRef<readonly SyncedVault[]>([])
  const problem = ref('')
  const isLinked = ref<boolean | null>(null)
  const isBusy = ref(false)

  async function load(): Promise<void> {
    const [listed, offered, found] = await Promise.all([
      api.listVaults(),
      api.listSyncedVaults(),
      identity.getIdentity(),
    ])
    vaults.value = listed.ok ? listed.value : []
    problem.value = listed.ok ? '' : listed.error
    // Without an identity Numen Sync does not run and refuses to list; the phone then has no synced vault to offer.
    synced.value = offered.ok ? offered.value : []
    if (found.ok) isLinked.value = found.value !== undefined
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

  async function choose(id: string): Promise<void> {
    const choice = findVaultChoice(id, synced.value)
    if (choice === null) return
    if (choice.kind === 'phone') return openMade(() => Promise.resolve(asValue(choice.id)))
    return openMade(() => api.createSyncedVault(choice.vault))
  }

  return {
    vaults,
    synced,
    isLinked,
    problem,
    isBusy,
    load,
    choose,
    create: () => openMade(() => api.createVault(WORDS.newVaultName)),
  }
}
