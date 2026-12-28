import { ref } from 'vue'
import { asValue, type Result } from '@numen/result'
import type { IdentityApi } from '@/entities/identity'
import { getVaultTitle, type Vault, type VaultApi } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { findVaultChoice } from '../lib/sections'
import { createVaultOpener } from './createVaultOpener'
import { useVaultListing } from './useVaultListing'

/**
 * The vaults of the phone and the synced vaults of the identity that are not on the phone yet, which `load` lists,
 * and `phoneIdentity`: the identity of the phone, undefined when it has none, and null until it is read.
 * Choosing one opens it, or makes it on the phone first when it is a synced vault, and making a new one opens it;
 * each ends with the vault the core opened passed to `onOpen`. Removing a vault of the phone that syncs from the phone
 * opens another vault of the phone in the core first when it is the open one, and passes that to `onOpen` once the
 * removal is done; a failed removal opens the vault again and leaves the window on it. The only vault of the phone is
 * left to the core, which fails it with an error. One runs at a time. A vault that
 * is not opened or made is reported to `onFailure`; `removeFromPhone` returns the result of the removal.
 */
export function useVaultSwitch(
  api: VaultApi,
  identity: IdentityApi,
  onOpen: (vault: Vault) => void,
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const listing = useVaultListing(api, identity)
  const isBusy = ref(false)
  const openMade = createVaultOpener({ api, isBusy, onOpen, reportFailed: createFailureReporter(onFailure) })

  async function choose(id: string): Promise<void> {
    const choice = findVaultChoice(id, listing.synced.value.away)
    if (choice === null) return
    const vault =
      choice.kind === 'phone' ? listing.vaults.value.find((one) => one.id === choice.id) : choice.vault
    const notOpened = t('vaults.notOpened', { name: getVaultTitle(vault?.name ?? '') })
    await openMade(
      () =>
        choice.kind === 'phone'
          ? Promise.resolve(asValue(choice.id))
          : api.createSyncedVault(choice.vault),
      { notMade: notOpened, notOpened },
    )
  }

  async function removeFromPhone(id: string, openId: string): Promise<Result<undefined, string>> {
    if (isBusy.value) return asValue(undefined)
    isBusy.value = true
    try {
      return id === openId ? await removeOpenVault(id) : await removeClosedVault(id)
    } finally {
      isBusy.value = false
    }
  }

  async function removeClosedVault(id: string): Promise<Result<undefined, string>> {
    const removed = await api.removeVaultCopy(id)
    if (removed.ok) await listing.load()
    return removed
  }

  async function removeOpenVault(id: string): Promise<Result<undefined, string>> {
    const other = listing.vaults.value.find((vault) => vault.id !== id)
    if (other === undefined) return api.removeVaultCopy(id)
    const opened = await api.openVault(other.id)
    if (!opened.ok) return opened
    const removed = await api.removeVaultCopy(id)
    if (!removed.ok) {
      await api.openVault(id)
      return removed
    }
    await listing.load()
    const shown = await api.getOpenVault()
    onOpen(shown.ok ? shown.value : other)
    return removed
  }

  return {
    listing,
    isBusy,
    choose,
    removeFromPhone,
    create: () =>
      openMade(() => api.createVault(t('vaults.newVaultName')), {
        notMade: t('vaults.notCreated'),
        notOpened: t('vaults.notOpened', { name: t('vaults.newVaultName') }),
      }),
  }
}
