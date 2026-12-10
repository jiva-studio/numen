import { computed, ref, shallowRef, type Ref } from 'vue'
import type { VaultSummary } from '@numen/plugin-sdk'
import { getCurrentDate } from '@numen/ui'
import { WITHOUT_START, type Vault, type VaultsClient } from '../api/vaults'
import { getVaultRows, type VaultRow } from './vaultRow'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'

const DEFAULT_POLL_EVERY_MS = 10_000

export type SyncPhase = 'hidden' | 'syncing' | 'synced' | 'waiting' | 'conflict' | 'paused'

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

export interface SyncState {
  readonly phase: Readonly<Ref<SyncPhase>>
  readonly rows: Readonly<Ref<readonly VaultRow[]>>
  readonly currentVault: CurrentVault
  refresh(): Promise<void>
  start(): void
  stop(): void
}

function getPhase(
  isReachable: boolean,
  connected: readonly Vault[],
  isSyncing: boolean,
): SyncPhase {
  if (!isReachable) return 'waiting'
  if (connected.some((vault) => vault.pausedDeletions)) return 'paused'
  if (connected.some((vault) => vault.conflictCount > 0 || vault.problem !== '')) return 'conflict'
  return isSyncing ? 'syncing' : 'synced'
}

export function createSyncState(
  client: Pick<VaultsClient, 'getStatus' | 'listVaults'>,
  options: { readonly pollEveryMs?: number; readonly timer?: Timer } = {},
): SyncState {
  const { pollEveryMs = DEFAULT_POLL_EVERY_MS, timer = GLOBAL_TIMER } = options
  const phase = ref<SyncPhase>('hidden')
  const rows = shallowRef<readonly VaultRow[]>([])
  const current = shallowRef<VaultSummary | null>(null)
  const isSyncChosen = ref(false)
  const unsynced = computed(() => {
    const vault = current.value
    if (!isSyncChosen.value || vault === null) return null
    return rows.value.some((row) => row.id === vault.id) ? null : vault
  })
  const poller = createPoller({ timer, delayMs: pollEveryMs, onFail: () => undefined })
  let syncAction = (): Promise<void> => Promise.resolve()

  const clear = (): void => {
    rows.value = []
    isSyncChosen.value = false
  }

  const hide = (): boolean => {
    phase.value = 'hidden'
    clear()
    return true
  }

  const update = async (): Promise<boolean> => {
    try {
      const status = await client.getStatus(WITHOUT_START)
      if (!status.hasIdentity) return hide()
      const { vaults } = await client.listVaults(WITHOUT_START)
      const connected = vaults.filter(
        (vault) => vault.state === 'connected' || vault.problem !== '',
      )
      if (!status.isSyncChosen && connected.length === 0) return hide()
      rows.value = getVaultRows(connected, getCurrentDate(), status.isReachable, [])
      isSyncChosen.value = status.isSyncChosen
      const isSyncing = status.isReachable && connected.some((vault) => vault.syncing)
      phase.value = getPhase(status.isReachable, connected, isSyncing)
      return true
    } catch {
      phase.value = 'hidden'
      clear()
      return false
    }
  }

  const poll = async (): Promise<void> => {
    await update()
    poller.runAgain(poll)
  }

  return {
    phase,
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
    refresh: async () => {
      await update()
    },
    start: () => {
      phase.value = 'syncing'
      poller.start(poll, true)
    },
    stop: poller.stop,
  }
}
