import { computed, shallowRef, type Ref } from 'vue'
import type { VaultSummary } from '@numen/plugin-sdk'
import { getCurrentDate } from '@numen/ui'
import type { DeletionsChoice, StatusChange, Vault } from '../api/vaults'
import type { StatusStore } from './statusStore'
import { getVaultRows, type VaultRow } from './vaultRow'

export type SyncPhase =
  | 'hidden'
  | 'syncing'
  | 'synced'
  | 'waiting'
  | 'notSyncing'
  | 'updatingKey'
  | 'conflict'
  | 'paused'

const NOT_SYNCING_KEY = 'not-syncing'
const UPDATING_KEY_KEY = 'updating-key'

/**
 * The vault the window shows. `unsynced` is that vault while Numen Sync is chosen on this device and the vault does
 * not sync, else null; `sync` runs the action `setSyncAction` gave.
 */
interface CurrentVault {
  readonly unsynced: Readonly<Ref<VaultSummary | null>>
  set(vault: VaultSummary | null): void
  setSyncAction(action: () => Promise<void>): void
  sync(): void
}

type ResolveAction = (vaultId: string, pauseId: string, choice: DeletionsChoice) => Promise<void>

/** `reason` is the text of the error that stops the sync, empty while none does. `resolveDeletions` runs the action `setResolveAction` gave. */
export interface SyncState {
  readonly phase: Readonly<Ref<SyncPhase>>
  readonly reason: Readonly<Ref<string>>
  readonly rows: Readonly<Ref<readonly VaultRow[]>>
  readonly currentVault: CurrentVault
  setResolveAction(action: ResolveAction): void
  resolveDeletions(vaultId: string, pauseId: string, choice: DeletionsChoice): void
}

/** What the status of the device says, before the vaults are looked at. */
interface DeviceFlags {
  readonly isStopped: boolean
  readonly isReachable: boolean
  readonly isUpdatingKey: boolean
}

function getPhase(
  { isStopped, isReachable, isUpdatingKey }: DeviceFlags,
  connected: readonly Vault[],
  isSyncing: boolean,
): SyncPhase {
  if (isStopped) return 'notSyncing'
  if (!isReachable) return 'waiting'
  if (isUpdatingKey) return 'updatingKey'
  if (connected.some((vault) => vault.pausedDeletions)) return 'paused'
  if (connected.some((vault) => vault.conflictCount > 0 || vault.problem !== '')) return 'conflict'
  return isSyncing ? 'syncing' : 'synced'
}

const getConnectedVaults = (change: StatusChange | undefined): readonly Vault[] | undefined => {
  if (change === undefined || !change.status.hasIdentity) return undefined
  const connected = change.vaults.filter(
    (vault) => vault.state === 'connected' || vault.problem !== '',
  )
  return !change.status.isSyncChosen && connected.length === 0 ? undefined : connected
}

/** What the title bar shows of the sync, from the last status of the store of the window. */
export function createSyncState(store: Pick<StatusStore, 'change'>): SyncState {
  const connected = computed(() => getConnectedVaults(store.change.value))
  const isReachable = computed(() => store.change.value?.status.isReachable === true)
  const reason = computed(
    () => store.change.value?.status.items.find((item) => item.key === NOT_SYNCING_KEY)?.text ?? '',
  )
  const isUpdatingKey = computed(
    () => store.change.value?.status.items.some((item) => item.key === UPDATING_KEY_KEY) === true,
  )
  const isSyncing = computed(
    () => isReachable.value && (connected.value ?? []).some((vault) => vault.syncing),
  )
  const rows = computed(() =>
    getVaultRows(connected.value ?? [], getCurrentDate(), isReachable.value, []),
  )
  const current = shallowRef<VaultSummary | null>(null)
  const unsynced = computed(() => {
    const vault = current.value
    const change = store.change.value
    if (vault === null || change === undefined || !change.status.hasIdentity) return null
    if (!change.status.isSyncChosen) return null
    return rows.value.some((row) => row.id === vault.id) ? null : vault
  })
  let syncAction = (): Promise<void> => Promise.resolve()
  let resolveAction: ResolveAction = () => Promise.resolve()
  return {
    phase: computed(() =>
      connected.value === undefined
        ? 'hidden'
        : getPhase(
            {
              isStopped: reason.value !== '',
              isReachable: isReachable.value,
              isUpdatingKey: isUpdatingKey.value,
            },
            connected.value,
            isSyncing.value,
          ),
    ),
    reason,
    rows,
    currentVault: {
      unsynced,
      set: (vault) => {
        current.value = vault
      },
      setSyncAction: (action) => {
        syncAction = action
      },
      sync: () => {
        syncAction().catch(() => undefined)
      },
    },
    setResolveAction: (action) => {
      resolveAction = action
    },
    resolveDeletions: (vaultId, pauseId, choice) => {
      resolveAction(vaultId, pauseId, choice).catch(() => undefined)
    },
  }
}
