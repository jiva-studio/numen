import { ref } from 'vue'
import { asValue } from '@numen/result'
import type { IdentityApi } from '@/entities/identity'
import { getVaultTitle, type Vault, type VaultApi } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { findVaultChoice } from '../lib/sections'
import { WORDS } from '../words'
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
 * is not opened or made is reported to `onFailure`; why a removal failed is `problem`.
 */
export function useVaultSwitch(
  api: VaultApi,
  identity: IdentityApi,
  onOpen: (vault: Vault) => void,
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const listing = useVaultListing(api, identity)
  const problem = ref('')
  const isBusy = ref(false)
  const openMade = createVaultOpener({ api, isBusy, onOpen, reportFailed: createFailureReporter(onFailure) })

  async function choose(id: string): Promise<void> {
    const choice = findVaultChoice(id, listing.synced.value.away)
    if (choice === null) return
    const vault =
      choice.kind === 'phone' ? listing.vaults.value.find((one) => one.id === choice.id) : choice.vault
    const notOpened = WORDS.notOpened(getVaultTitle(vault?.name ?? ''))
    await openMade(
      () =>
        choice.kind === 'phone'
          ? Promise.resolve(asValue(choice.id))
          : api.createSyncedVault(choice.vault),
      { notMade: notOpened, notOpened },
    )
  }

  async function removeFromPhone(id: string, openId: string): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    problem.value = ''
    try {
      problem.value = id === openId ? await removeOpenVault(id) : await removeClosedVault(id)
    } finally {
      isBusy.value = false
    }
  }

  async function removeClosedVault(id: string): Promise<string> {
    const removed = await api.removeVaultCopy(id)
    if (!removed.ok) return removed.error
    await listing.load()
    return ''
  }

  async function removeOpenVault(id: string): Promise<string> {
    const other = listing.vaults.value.find((vault) => vault.id !== id)
    if (other === undefined) {
      const removed = await api.removeVaultCopy(id)
      return removed.ok ? '' : removed.error
    }
    const opened = await api.openVault(other.id)
    if (!opened.ok) return opened.error
    const removed = await api.removeVaultCopy(id)
    if (!removed.ok) {
      await api.openVault(id)
      return removed.error
    }
    await listing.load()
    const shown = await api.getOpenVault()
    if (!shown.ok) return shown.error
    onOpen(shown.value)
    return ''
  }

  return {
    listing,
    problem,
    isBusy,
    choose,
    removeFromPhone,
    create: () =>
      openMade(() => api.createVault(WORDS.newVaultName), {
        notMade: WORDS.notCreated,
        notOpened: WORDS.notOpened(WORDS.newVaultName),
      }),
  }
}
