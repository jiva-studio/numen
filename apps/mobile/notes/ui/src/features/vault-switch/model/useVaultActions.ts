import { computed, ref, shallowRef } from 'vue'
import type { SheetAction } from '@numen/mobile-ui'
import type { SubscriptionApi } from '@/entities/subscription'
import type { VaultSync, VaultSyncState } from '@/entities/synced-vault'
import { getVaultTitle, type Vault, type VaultApi } from '@/entities/vault'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { useVaultSwitch } from './useVaultSwitch'

/** What the phone has: whether it has an identity, undefined while not known, its vaults, and the synced vaults not on it. */
interface PhoneFacts {
  readonly hasIdentity: boolean | undefined
  readonly vaultCount: number
  readonly awayIds: readonly string[]
}

interface VaultActionsDeps {
  readonly vaults: VaultApi
  readonly sync: VaultSync
  readonly subscription: Pick<SubscriptionApi, 'current'>
  readonly switcher: Pick<ReturnType<typeof useVaultSwitch>, 'listing' | 'removeFromPhone'>
  readonly getPhone: () => PhoneFacts
  readonly onRenamed: (vault: Vault) => void
  readonly onFailure: (failure: ActionFailure) => void
}

/**
 * What the person can do with the vault `open` was given: rename it; with an identity and a plan turn its sync on or
 * off; and remove it from the phone when it syncs, or, while the phone has another vault, delete it when it does not.
 * While it is not known whether the vault syncs, renaming alone is offered.
 */
export function useVaultActions(deps: VaultActionsDeps) {
  const reportFailed = createFailureReporter(deps.onFailure)
  const vault = shallowRef<Vault>({ id: '', name: '' })
  const state = shallowRef<VaultSyncState | undefined>()
  const isOpen = ref(false)
  const name = computed(() => getVaultTitle(vault.value.name))
  const isSynced = computed(() => state.value !== undefined && state.value.kind !== 'off')

  const canStartSync = computed(() => hasSyncPlan(deps))
  const canSwitchSync = computed(() => {
    if (state.value?.kind === 'on') return Boolean(deps.subscription.current.value)
    return state.value?.kind === 'off' && canStartSync.value
  })

  const removal = computed(() => {
    if (isSynced.value) return { text: t('settings.sync.removeFromPhone'), hint: t('vaults.removeHint') }
    const hasCopy = deps.getPhone().awayIds.includes(state.value?.copyId ?? '')
    return { text: t('vaults.delete'), hint: t(hasCopy ? 'vaults.deleteHintCloud' : 'vaults.deleteHint') }
  })
  const items = computed<readonly SheetAction[]>(() => [
    { id: 'rename', text: t('vaults.rename') },
    ...(canSwitchSync.value
      ? [{ id: 'sync', text: t(isSynced.value ? 'vaults.turnOffSync' : 'vaults.turnOnSync') }]
      : []),
    ...(state.value && deps.getPhone().vaultCount > 1
      ? [{ id: 'remove', text: removal.value.text, tone: 'alarm' as const }]
      : []),
  ])

  /** Opens the menu of the vault once it is read whether the vault syncs. */
  async function open(asked: Vault): Promise<void> {
    vault.value = asked
    const read = await readSyncState(deps, asked.id)
    if (vault.value !== asked) return
    state.value = read
    isOpen.value = true
  }

  async function rename(next: string): Promise<void> {
    const { id } = vault.value
    const answer = await deps.vaults.renameVault(id, next)
    if (answer.ok) deps.onRenamed({ id, name: next })
    else reportFailed(t('vaults.notRenamed', { name: name.value }), answer.error)
  }

  async function switchSync(): Promise<void> {
    const { id } = vault.value
    const wasSynced = isSynced.value
    const answer = await (wasSynced ? deps.sync.disable(id) : deps.sync.enable(id))
    if (answer.ok) return
    const title = wasSynced ? 'vaults.syncNotTurnedOff' : 'settings.sync.notTurnedOn'
    reportFailed(t(title), answer.error)
  }

  async function remove(): Promise<void> {
    const { id } = vault.value
    const title = t('settings.sync.vaultNotRemoved', { name: name.value })
    const wasSynced = isSynced.value
    await deps.switcher.listing.load()
    const shown = await deps.vaults.getOpenVault()
    const removed = shown.ok ? await deps.switcher.removeFromPhone(id, shown.value.id, wasSynced) : shown
    if (!removed.ok) reportFailed(title, removed.error)
  }

  return {
    vault,
    name,
    items,
    isOpen,
    canStartSync,
    removal,
    open,
    acts: { rename, switchSync, remove },
  }
}

function hasSyncPlan({ getPhone, subscription }: VaultActionsDeps): boolean {
  const plan = subscription.current.value
  if (!getPhone().hasIdentity || !plan) return false
  return plan.state !== 'expired' && plan.state !== 'onHold'
}

async function readSyncState({ getPhone, sync }: VaultActionsDeps, id: string): Promise<VaultSyncState | undefined> {
  const { hasIdentity } = getPhone()
  if (hasIdentity === undefined) return undefined
  if (!hasIdentity) return { kind: 'off', copyId: '' }
  const read = await sync.getState(id)
  return read.ok ? read.value : undefined
}
