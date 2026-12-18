import { ref } from 'vue'
import { asValue, type Result } from '@numen/result'
import type { IdentityApi } from '@/entities/identity'
import type { Vault, VaultApi } from '@/entities/vault'
import { findVaultChoice } from '../lib/sections'
import { WORDS } from '../words'
import { useVaultListing } from './useVaultListing'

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
  const listing = useVaultListing(api, identity)
  const problem = ref('')
  const isBusy = ref(false)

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
    const choice = findVaultChoice(id, listing.synced.value)
    if (choice === null) return
    if (choice.kind === 'phone') return openMade(() => Promise.resolve(asValue(choice.id)))
    return openMade(() => api.createSyncedVault(choice.vault))
  }

  return {
    listing,
    problem,
    isBusy,
    choose,
    create: () => openMade(() => api.createVault(WORDS.newVaultName)),
  }
}
