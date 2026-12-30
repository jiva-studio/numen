/**
 * The vaults of the page Vaults: every vault of the phone, each with how it syncs, and the synced vaults of the identity
 * not on the phone. `menu` holds what can be done with a vault of the phone, and `applyAction` does it; a vault in the cloud is
 * made on the phone; a new vault is made on the phone under the name `names` asks for and starts to sync when the
 * identity has a plan. The vault the core opens in place of a removed open one goes to `onVaultOpen`, and a renamed one
 * to `onVaultRename`. One action runs at a time, and one that failed is reported to `onFailure`; why the vaults could not
 * be listed is `problem`.
 */
import { computed, ref, shallowRef, type Ref } from 'vue'
import { getSyncValue, type RemoteVault, type VaultSync } from '@/entities/synced-vault'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import type { SubscriptionApi } from '@/entities/subscription'
import type { Vault, VaultApi } from '@/entities/vault'
import type { SettingsState } from '@/features/settings-state'
import { useVaultActions, useVaultSwitch, type VaultNaming } from '@/features/vault-switch'
import { getNow, reportFailure, runInBackground } from '@numen/ui'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { SyncState } from './useSyncPage'

/** A vault of the phone as the page shows it: `value` is how it syncs, empty while it is not known. */
export interface PhoneVaultRow {
  readonly id: string
  readonly name: string
  readonly value: string
  readonly isSynced: boolean | undefined
}

interface PhoneVaultsApis {
  readonly vaults: VaultApi
  readonly vaultSync: VaultSync
  readonly identity: IdentityApi
  readonly subscription: SubscriptionApi
  readonly onVaultOpen: (vault: Vault) => void
  readonly onVaultRename: (vault: Vault) => void
}

export function usePhoneVaults(
  apis: PhoneVaultsApis,
  sync: SyncState,
  { vaults, identity }: Pick<SettingsState, 'vaults' | 'identity'>,
  onFailure: (failure: ActionFailure) => void,
) {
  const switcher = useVaultSwitch(apis.vaults, apis.identity, apis.onVaultOpen)
  const reportFailed = createFailureReporter(onFailure)
  const problem = ref('')
  const isBusy = ref(false)
  const names = useVaultNames((step) => runInBackground(run(step), reportFailure))
  const { status } = sync.connection
  const remote: Ref<readonly RemoteVault[]> = sync.connection.connect.remote

  const phone = computed<readonly PhoneVaultRow[]>(() =>
    vaults.current.value.map(({ id, name }) => ({ id, name, ...getVaultSync(id, identity.current.value, status.value) })),
  )
  const cloud = computed(() => remote.value.filter((one) => !one.isConnected))

  const menu = useVaultActions({
    vaults: apis.vaults,
    sync: apis.vaultSync,
    subscription: apis.subscription,
    switcher,
    getPhone: () => ({
      hasIdentity: identity.current.value === undefined ? undefined : identity.current.value !== null,
      vaultCount: vaults.current.value.length,
      awayIds: cloud.value.map((one) => one.remoteId),
    }),
    onRenamed: apis.onVaultRename,
    onFailure,
  })

  async function load(): Promise<void> {
    const listed = await vaults.update(() => apis.vaults.listVaults())
    problem.value = listed.ok ? '' : listed.error
  }

  /** Lists the vaults of the phone and, with an identity, those of the cloud. */
  async function loadAll(): Promise<void> {
    await Promise.all([load(), ...(identity.current.value ? [sync.connection.connect.load()] : [])])
  }

  async function run(step: () => Promise<void>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    try {
      await step()
      await loadAll()
    } finally {
      isBusy.value = false
    }
  }

  async function getFromCloud(vault: RemoteVault): Promise<void> {
    const made = await apis.vaults.createSyncedVault({ remoteId: vault.remoteId, name: vault.name })
    if (!made.ok) reportFailed(t('settings.sync.vaultNotDownloaded', { name: vault.name }), made.error)
  }

  async function create(name: string): Promise<void> {
    const made = await apis.vaults.createVault(name)
    if (!made.ok) {
      reportFailed(t('vaults.notCreated'), made.error)
      return
    }
    if (!menu.canStartSync.value) return
    const connected = await apis.vaultSync.enable(made.value)
    if (!connected.ok) reportFailed(t('settings.sync.notTurnedOn'), connected.error)
  }

  async function applyAction(action: 'rename' | 'sync' | 'remove'): Promise<void> {
    if (action === 'rename') names.ask('rename', menu.name.value, menu.acts.rename)
    else await run(action === 'sync' ? menu.acts.switchSync : menu.acts.remove)
  }

  return {
    phone,
    cloud,
    problem,
    names: { naming: names.naming, askNew: () => names.ask('new', '', create) },
    menu,
    load,
    applyAction,
    getFromCloud: (vault: RemoteVault): Promise<void> => run(() => getFromCloud(vault)),
  }
}

export type PhoneVaults = ReturnType<typeof usePhoneVaults>

function useVaultNames(run: (step: () => Promise<void>) => void) {
  const naming = shallowRef<VaultNaming | null>(null)
  return {
    naming,
    ask(kind: VaultNaming['kind'], name: string, apply: (name: string) => Promise<void>): void {
      naming.value = { kind, name, apply: (given) => run(() => apply(given)) }
    },
  }
}

function getVaultSync(
  id: string,
  identity: PhoneIdentity | null | undefined,
  status: SyncState['connection']['status']['value'],
): Pick<PhoneVaultRow, 'value' | 'isSynced'> {
  const off = { value: t('settings.sync.vaultOff'), isSynced: false }
  if (identity === null) return off
  if (status === undefined) return { value: '', isSynced: undefined }
  const synced = status.vaults.find((one) => one.id === id)
  const isSynced = synced?.state === 'connected' || synced?.state === 'received'
  return isSynced ? { value: getSyncValue(synced, getNow()), isSynced } : off
}
