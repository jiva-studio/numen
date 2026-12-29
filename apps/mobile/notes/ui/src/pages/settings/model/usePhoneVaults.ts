/**
 * The vaults of the Sync page: every vault of the phone, each with how it syncs, and the synced vaults of the identity
 * not on the phone. A vault of the phone that is not synced becomes a new synced vault; a vault in the cloud is made on
 * the phone; a new vault is made on the phone under the name `naming` asks for and becomes a new synced vault; a synced vault is
 * removed from the phone, and the vault the core opens in place of the open one goes to `onVaultOpen`. One runs at a
 * time, and one that failed is reported to `onFailure`; why the vaults could not be listed is `problem`.
 */
import { computed, ref, shallowRef, type Ref } from 'vue'
import { getSyncLabel, getSyncValue, type RemoteVault, type VaultSync } from '@/entities/synced-vault'
import type { IdentityApi } from '@/entities/identity'
import type { Vault, VaultApi } from '@/entities/vault'
import { useVaultSwitch, type VaultNaming } from '@/features/vault-switch'
import { getNow, reportFailure, runInBackground } from '@numen/ui'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { KnownValue } from '@/shared/model/knownValue'
import type { SyncState } from './useSyncPage'

/**
 * A vault of the phone as the Sync page shows it; while its sync is not known, `isSynced` is undefined and it has no
 * words: `value` is short, for the row, and `detail` full, for the sheet. */
export interface PhoneVaultRow {
  readonly id: string
  readonly name: string
  readonly value: string
  readonly detail: string
  readonly isSynced: boolean | undefined
}

type SyncWords = Pick<PhoneVaultRow, 'value' | 'detail'>

function getSyncWords(vault: Parameters<typeof getSyncLabel>[0]): SyncWords {
  return { value: getSyncValue(vault, getNow()), detail: getSyncLabel(vault, getNow()) }
}

function getOffWords(): SyncWords {
  const off = t('settings.sync.vaultOff')
  return { value: off, detail: off }
}

export function usePhoneVaults(
  apis: { vaults: VaultApi; vaultSync: VaultSync; identity: IdentityApi; onVaultOpen: (vault: Vault) => void },
  sync: SyncState,
  vaults: KnownValue<readonly Vault[]>,
  onFailure: (failure: ActionFailure) => void,
) {
  const switcher = useVaultSwitch(apis.vaults, apis.identity, apis.onVaultOpen)
  const reportFailed = createFailureReporter(onFailure)
  const problem = ref('')
  const isBusy = ref(false)
  const naming = shallowRef<VaultNaming | null>(null)
  const { status } = sync.connection
  const remote: Ref<readonly RemoteVault[]> = sync.connection.connect.remote

  const phone = computed<readonly PhoneVaultRow[]>(() =>
    vaults.current.value.map((vault) => {
      const current = status.value
      if (current === undefined) return { id: vault.id, name: vault.name, value: '', detail: '', isSynced: undefined }
      const synced = current.vaults.find((one) => one.id === vault.id)
      const isSynced = synced?.state === 'connected' || synced?.state === 'received'
      return {
        id: vault.id,
        name: vault.name,
        ...(isSynced ? getSyncWords(synced) : getOffWords()),
        isSynced,
      }
    }),
  )
  const cloud = computed(() => remote.value.filter((one) => !one.isConnected))

  async function load(): Promise<void> {
    const listed = await vaults.update(() => apis.vaults.listVaults())
    problem.value = listed.ok ? '' : listed.error
  }

  async function run(step: () => Promise<void>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    try {
      await step()
      await Promise.all([load(), sync.connection.connect.load()])
    } finally {
      isBusy.value = false
    }
  }

  async function connectVault(id: string): Promise<void> {
    const connected = await apis.vaultSync.enable(id)
    if (!connected.ok) reportFailed(t('settings.sync.notTurnedOn'), connected.error)
  }

  async function getFromCloud(vault: RemoteVault): Promise<void> {
    const made = await apis.vaults.createSyncedVault({ remoteId: vault.remoteId, name: vault.name })
    if (!made.ok) reportFailed(t('settings.sync.vaultNotDownloaded', { name: vault.name }), made.error)
  }

  async function create(name: string): Promise<void> {
    const made = await apis.vaults.createVault(name)
    if (made.ok) await connectVault(made.value)
    else reportFailed(t('vaults.notCreated'), made.error)
  }

  async function removeFromPhone(vault: PhoneVaultRow): Promise<void> {
    await switcher.listing.load()
    const open = await apis.vaults.getOpenVault()
    const removed = open.ok ? await switcher.removeFromPhone(vault.id, open.value.id, true) : open
    if (!removed.ok) reportFailed(t('settings.sync.vaultNotRemoved', { name: vault.name }), removed.error)
    await Promise.all([load(), sync.connection.connect.load()])
  }

  function askName(): void {
    const apply = (name: string): void => runInBackground(run(() => create(name)), reportFailure)
    naming.value = { kind: 'new', name: '', apply }
  }

  return {
    phone,
    cloud,
    problem,
    naming,
    askName,
    load,
    act: {
      removeFromPhone,
      turnOnSync: (id: string): Promise<void> => run(() => connectVault(id)),
      getFromCloud: (vault: RemoteVault): Promise<void> => run(() => getFromCloud(vault)),
    },
  }
}

export type PhoneVaults = ReturnType<typeof usePhoneVaults>
