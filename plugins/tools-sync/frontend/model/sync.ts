import { ref, shallowRef, type Ref } from 'vue'
import { getCurrentDate } from '@numen/ui'
import type { Vault, VaultsClient } from '../api/vaults'
import { getRow, getSyncPercent, type VaultRow } from './vaultRow'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'

const DEFAULT_POLL_EVERY_MS = 10_000

export type SyncPhase = 'hidden' | 'syncing' | 'synced' | 'waiting' | 'conflict' | 'paused'

export interface SyncState {
  readonly phase: Readonly<Ref<SyncPhase>>
  readonly percent: Readonly<Ref<number | null>>
  readonly rows: Readonly<Ref<readonly VaultRow[]>>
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
  if (connected.some((vault) => vault.conflictCount > 0)) return 'conflict'
  return isSyncing ? 'syncing' : 'synced'
}

export function createSyncState(
  client: Pick<VaultsClient, 'getStatus' | 'listVaults'>,
  options: { readonly pollEveryMs?: number; readonly timer?: Timer } = {},
): SyncState {
  const { pollEveryMs = DEFAULT_POLL_EVERY_MS, timer = GLOBAL_TIMER } = options
  const phase = ref<SyncPhase>('hidden')
  const percent = ref<number | null>(null)
  const rows = shallowRef<readonly VaultRow[]>([])
  const poller = createPoller({ timer, delayMs: pollEveryMs, onFail: () => undefined })

  const clear = (): void => {
    percent.value = null
    rows.value = []
  }

  const hide = (): boolean => {
    phase.value = 'hidden'
    clear()
    return true
  }

  const update = async (): Promise<boolean> => {
    try {
      const status = await client.getStatus()
      if (!status.hasIdentity) return hide()
      const { vaults } = await client.listVaults()
      const connected = vaults.filter((vault) => vault.state === 'connected')
      if (!status.isSyncChosen && connected.length === 0) return hide()
      rows.value = connected.map((vault) => getRow(vault, getCurrentDate(), status.isReachable, []))
      const isSyncing = status.isReachable && connected.some((vault) => vault.syncing)
      percent.value = isSyncing ? getSyncPercent(connected) : null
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
    percent,
    rows,
    start: () => {
      phase.value = 'syncing'
      poller.start(poll, true)
    },
    stop: poller.stop,
  }
}
