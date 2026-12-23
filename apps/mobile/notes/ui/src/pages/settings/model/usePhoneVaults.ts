/**
 * The vaults of the Sync page: every vault of the phone, each with how it syncs, and the synced vaults of the identity
 * not on the phone. A vault of the phone that is not synced becomes a new synced vault; a vault in the cloud is made on
 * the phone; a new vault is made on the phone under the name given and becomes a new synced vault; a synced vault is
 * removed from the phone, and the vault the core opens in place of the open one goes to `onVaultOpen`. One runs at a
 * time; a failure is `problem`. `asked` is the vault of the phone whose sheet is open; a failed removal opens it
 * again with the error in `removal`.
 */
import { computed, ref, shallowRef, type Ref } from 'vue'
import type { Result } from '@numen/result'
import { getSyncLabel, type RemoteVault, type SyncApi } from '@/entities/synced-vault'
import type { IdentityApi } from '@/entities/identity'
import type { Vault, VaultApi } from '@/entities/vault'
import { useVaultSwitch } from '@/features/vault-switch'
import type { KnownValue } from '@/shared/model/knownValue'
import type { SyncState } from './useSyncPage'
import { WORDS } from '../words'

/** A vault of the phone as the Sync page shows it; while its sync is not known, `isSynced` is undefined and it has no detail. */
export interface PhoneVaultRow {
  readonly id: string
  readonly name: string
  readonly detail: string
  readonly isSynced: boolean | undefined
}

export function usePhoneVaults(
  apis: { vaults: VaultApi; sync: SyncApi; identity: IdentityApi; onVaultOpen: (vault: Vault) => void },
  sync: SyncState,
  vaults: KnownValue<readonly Vault[]>,
) {
  const switcher = useVaultSwitch(apis.vaults, apis.identity, apis.onVaultOpen)
  const removal = ref('')
  const asked = shallowRef<PhoneVaultRow | null>(null)
  const problem = ref('')
  const isBusy = ref(false)
  const isNaming = ref(false)
  const { status } = sync.connection
  const remote: Ref<readonly RemoteVault[]> = sync.connection.connect.remote

  const phone = computed<readonly PhoneVaultRow[]>(() =>
    vaults.current.value.map((vault) => {
      const current = status.value
      if (current === undefined) return { id: vault.id, name: vault.name, detail: '', isSynced: undefined }
      const synced = current.vaults.find((one) => one.id === vault.id)
      const isSynced = synced !== undefined && synced.state !== 'notConnected'
      return {
        id: vault.id,
        name: vault.name,
        detail: isSynced ? getSyncLabel(current, synced, true) : WORDS.onlyOnPhone,
        isSynced,
      }
    }),
  )
  const cloud = computed(() => remote.value.filter((one) => !one.isConnected))

  async function load(): Promise<void> {
    const listed = await vaults.update(() => apis.vaults.listVaults())
    if (!listed.ok) problem.value = listed.error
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

  async function removeFromPhone(vault: PhoneVaultRow): Promise<void> {
    removal.value = ''
    await switcher.listing.load()
    const open = await apis.vaults.getOpenVault()
    if (open.ok) await switcher.removeFromPhone(vault.id, open.value.id)
    removal.value = open.ok ? switcher.problem.value : open.error
    if (removal.value) asked.value = vault
    await Promise.all([load(), sync.connection.connect.load()])
  }

  return {
    phone,
    cloud,
    problem,
    removal,
    asked,
    isNaming,
    load,
    act: {
      removeFromPhone,
      turnOnSync: (id: string): Promise<void> => run(() => apis.sync.connectVault({ vaultId: id, mode: 'new' })),
      getFromCloud: (vault: RemoteVault): Promise<void> =>
        run(() => apis.vaults.createSyncedVault({ remoteId: vault.remoteId, name: vault.name })),
      create: (name: string): Promise<void> =>
        run(async () => {
          const made = await apis.vaults.createVault(name)
          return made.ok ? apis.sync.connectVault({ vaultId: made.value, mode: 'new' }) : made
        }),
    },
  }
}

export type PhoneVaults = ReturnType<typeof usePhoneVaults>
