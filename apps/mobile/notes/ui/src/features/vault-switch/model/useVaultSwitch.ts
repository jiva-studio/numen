import { ref } from 'vue'
import { asValue } from '@numen/result'
import type { IdentityApi } from '@/entities/identity'
import { getVaultTitle, type Vault, type VaultApi } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { findVaultChoice } from '../lib/sections'
import { createVaultOpener } from './createVaultOpener'
import { createVaultRemover } from './createVaultRemover'
import { useVaultListing } from './useVaultListing'

/**
 * The vaults of the phone and the synced vaults of the identity that are not on the phone yet, which `load` lists,
 * and `phoneIdentity`: the identity of the phone, undefined when it has none, and null until it is read.
 * Choosing one opens it, or makes it on the phone first when it is a synced vault, and making a new one opens it;
 * each ends with the vault the core opened passed to `onOpen`. One runs at a time. A vault that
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

  return {
    listing,
    isBusy,
    choose,
    removeFromPhone: createVaultRemover({ api, isBusy, listing, onOpen }),
    create: (name: string) =>
      openMade(() => api.createVault(name), {
        notMade: t('vaults.notCreated'),
        notOpened: t('vaults.notOpened', { name: getVaultTitle(name) }),
      }),
  }
}
