import { computed, shallowRef, type Ref } from 'vue'
import type { VaultSummary } from '@numen/plugin-sdk'
import { getCurrentDate } from '@numen/ui'
import type { DeletionsChoice, SyncPhase } from '../api/vaults'
import { getErrorText } from '../../lib/t'
import type { StatusStore } from './statusStore'
import { getVaultRows, type VaultRow } from './vaultRow'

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

/** What the title bar shows of the sync, from the last status of the store of the window. */
export function createSyncState(store: Pick<StatusStore, 'change'>): SyncState {
  const rows = computed(() => {
    const change = store.change.value
    return change?.status.hasIdentity === true
      ? getVaultRows(change.vaults, getCurrentDate(), [])
      : []
  })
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
    phase: computed(() => store.change.value?.phase ?? 'none'),
    reason: computed(() => {
      const status = store.change.value?.status
      return status ? getErrorText({ ...status, message: status.stopReason }) : ''
    }),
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
