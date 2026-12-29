import type { Ref } from 'vue'
import { asValue, type Result } from '@numen/result'
import type { Vault, VaultApi } from '@/entities/vault'
import type { useVaultListing } from './useVaultListing'

interface VaultRemoverDeps {
  readonly api: VaultApi
  readonly isBusy: Ref<boolean>
  readonly listing: ReturnType<typeof useVaultListing>
  readonly onOpen: (vault: Vault) => void
}

/**
 * Removes the vault `id` from the phone, one at a time, and returns the result. `isSynced` says that the cloud keeps it;
 * otherwise it is deleted for good. The open one makes the core open another vault first, which is passed to `onOpen` once
 * the removal is done; a failed removal opens the vault again and leaves the window on it. The only vault of the phone
 * is left to the core, which fails it with an error.
 */
export function createVaultRemover({ api, isBusy, listing, onOpen }: VaultRemoverDeps) {
  async function removeOpenVault(
    id: string,
    isSynced: boolean,
  ): Promise<Result<undefined, string>> {
    const other = listing.vaults.value.find((vault) => vault.id !== id)
    if (other === undefined) return api.removeVault(id, isSynced)
    const opened = await api.openVault(other.id)
    if (!opened.ok) return opened
    const removed = await api.removeVault(id, isSynced)
    if (!removed.ok) {
      await api.openVault(id)
      return removed
    }
    await listing.load()
    const shown = await api.getOpenVault()
    onOpen(shown.ok ? shown.value : other)
    return removed
  }

  async function removeClosedVault(
    id: string,
    isSynced: boolean,
  ): Promise<Result<undefined, string>> {
    const removed = await api.removeVault(id, isSynced)
    if (removed.ok) await listing.load()
    return removed
  }

  return async (
    id: string,
    openId: string,
    isSynced: boolean,
  ): Promise<Result<undefined, string>> => {
    if (isBusy.value) return asValue(undefined)
    isBusy.value = true
    try {
      return await (id === openId ? removeOpenVault(id, isSynced) : removeClosedVault(id, isSynced))
    } finally {
      isBusy.value = false
    }
  }
}
