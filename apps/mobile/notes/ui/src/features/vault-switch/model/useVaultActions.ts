import { computed, shallowRef } from 'vue'
import type { SheetAction } from '@numen/mobile-ui'
import type { SubscriptionApi } from '@/entities/subscription'
import type { VaultSync, VaultSyncState } from '@/entities/synced-vault'
import { getVaultTitle, type Vault, type VaultApi } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { useVaultSwitch } from './useVaultSwitch'

interface VaultActionsDeps {
  readonly vaults: VaultApi
  readonly sync: VaultSync
  readonly subscription: Pick<SubscriptionApi, 'current'>
  readonly switcher: ReturnType<typeof useVaultSwitch>
  readonly getOpenId: () => string
  readonly onRenamed: (vault: Vault) => void
  readonly onFailure: (failure: ActionFailure) => void
}

/**
 * What the person can do with the open vault: rename it; with an identity and a plan turn its sync on or off; and,
 * while the phone has another vault, remove it from the phone when it syncs or delete it when it does not. While it is not
 * known whether the vault syncs, renaming alone is offered.
 */
export function useVaultActions(deps: VaultActionsDeps) {
  const { listing } = deps.switcher
  const reportFailed = createFailureReporter(deps.onFailure)
  const state = shallowRef<VaultSyncState | undefined>()
  const vault = computed(() => listing.vaults.value.find((one) => one.id === deps.getOpenId()))
  const name = computed(() => getVaultTitle(vault.value?.name ?? ''))
  const isSynced = computed(() => state.value?.kind === 'on')

  const canSwitchSync = computed(() => {
    const plan = deps.subscription.current.value
    if (!listing.phoneIdentity.value || !plan || !state.value) return false
    if (state.value.kind === 'received') return false
    return isSynced.value || (plan.state !== 'expired' && plan.state !== 'onHold')
  })

  const items = computed<readonly SheetAction[]>(() => {
    const canRemove =
      listing.vaults.value.length > 1 &&
      state.value !== undefined &&
      state.value.kind !== 'received'
    return [
      { id: 'rename', text: t('vaults.rename') },
      ...(canSwitchSync.value
        ? [{ id: 'sync', text: t(isSynced.value ? 'vaults.turnOffSync' : 'vaults.turnOnSync') }]
        : []),
      ...(canRemove ? [{ id: 'remove', text: removeText.value, tone: 'alarm' as const }] : []),
    ]
  })

  const removeText = computed(() =>
    t(isSynced.value ? 'settings.sync.removeFromPhone' : 'vaults.delete'),
  )
  const removeHint = computed(() => {
    if (isSynced.value) return t('vaults.removeHint')
    const copyId = state.value?.copyId
    const hasCopy = listing.synced.value.away.some((one) => one.remoteId === copyId)
    return t(hasCopy ? 'vaults.deleteHintCloud' : 'vaults.deleteHint')
  })

  /** Lists the vaults, then reads whether the open one syncs. A phone without an identity syncs nothing. */
  async function load(): Promise<void> {
    await listing.load()
    state.value = undefined
    const identity = listing.phoneIdentity.value
    if (identity === null) return
    if (identity === undefined) {
      state.value = { kind: 'off', copyId: '' }
      return
    }
    const id = deps.getOpenId()
    const read = await deps.sync.getState(id)
    if (read.ok && id === deps.getOpenId()) state.value = read.value
  }

  async function rename(next: string): Promise<void> {
    const renamed = vault.value
    if (!renamed) return
    const answer = await deps.vaults.renameVault(renamed.id, next)
    if (answer.ok) deps.onRenamed({ id: renamed.id, name: next })
    else reportFailed(t('vaults.notRenamed', { name: name.value }), answer.error)
  }

  async function switchSync(): Promise<void> {
    const id = deps.getOpenId()
    const wasSynced = isSynced.value
    const answer = await (wasSynced ? deps.sync.disable(id) : deps.sync.enable(id))
    if (answer.ok) return
    const title = wasSynced ? 'vaults.syncNotTurnedOff' : 'settings.sync.notTurnedOn'
    reportFailed(t(title), answer.error)
  }

  async function remove(): Promise<void> {
    const id = deps.getOpenId()
    const title = t('settings.sync.vaultNotRemoved', { name: name.value })
    const removed = await deps.switcher.removeFromPhone(id, id, isSynced.value)
    if (!removed.ok) reportFailed(title, removed.error)
  }

  return {
    vault,
    name,
    items,
    removal: { text: removeText, hint: removeHint },
    load,
    rename,
    switchSync,
    remove,
  }
}
