/**
 * The vaults of the Sync page: every vault of the phone, each with how it syncs, and the synced vaults of the identity
 * not on the phone. A vault of the phone that is not synced becomes a new synced vault; a vault in the cloud is made on
 * the phone; a new vault is made on the phone under the name given and becomes a new synced vault. One runs at a time;
 * a failure is `problem`.
 */
import { computed, ref, shallowRef, type Ref } from 'vue'
import type { Result } from '@numen/result'
import { getSyncLabel, type RemoteVault, type SyncApi } from '@/entities/synced-vault'
import type { Vault, VaultApi } from '@/entities/vault'
import type { SyncState } from './useSyncPage'
import { WORDS } from '../words'

/** A vault of the phone as the Sync page shows it. */
export interface PhoneVaultRow {
  readonly id: string
  readonly name: string
  readonly detail: string
  readonly isSynced: boolean
}

export function usePhoneVaults(apis: { vaults: VaultApi; sync: SyncApi }, sync: SyncState) {
  const vaults = shallowRef<readonly Vault[]>([])
  const problem = ref('')
  const isBusy = ref(false)
  const isNaming = ref(false)
  const { status } = sync
  const remote: Ref<readonly RemoteVault[]> = sync.connection.connect.remote

  const phone = computed<readonly PhoneVaultRow[]>(() =>
    vaults.value.map((vault) => {
      const current = status.value
      const synced = current?.vaults.find((one) => one.id === vault.id)
      const isSynced = current !== undefined && synced !== undefined && synced.state !== 'notConnected'
      return {
        id: vault.id,
        name: vault.name,
        detail: isSynced ? getSyncLabel(current, synced) : WORDS.onlyOnPhone,
        isSynced,
      }
    }),
  )
  const cloud = computed(() => remote.value.filter((one) => !one.isConnected))

  async function load(): Promise<void> {
    const listed = await apis.vaults.listVaults()
    if (listed.ok) vaults.value = listed.value
    else problem.value = listed.error
  }

  async function run(step: () => Promise<Result<unknown, string>>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    problem.value = ''
    try {
      const done = await step()
      if (!done.ok) problem.value = done.error
      await Promise.all([load(), sync.connection.connect.load()])
    } finally {
      isBusy.value = false
    }
  }

  return {
    phone,
    cloud,
    problem,
    isNaming,
    load,
    turnOnSync: (id: string): Promise<void> => run(() => apis.sync.connectVault({ vaultId: id, mode: 'new' })),
    getFromCloud: (vault: RemoteVault): Promise<void> =>
      run(() => apis.vaults.createSyncedVault({ remoteId: vault.remoteId, name: vault.name })),
    create: (name: string): Promise<void> =>
      run(async () => {
        const made = await apis.vaults.createVault(name)
        return made.ok ? apis.sync.connectVault({ vaultId: made.value, mode: 'new' }) : made
      }),
  }
}

export type PhoneVaults = ReturnType<typeof usePhoneVaults>
