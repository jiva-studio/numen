import type { VaultFlagsHost } from '@numen/plugin-sdk'
import { WITHOUT_START, type VaultsClient } from '../api/vaults'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'

const SYNCED_FLAG = 'isSynced'
const IDENTITY_FLAG = 'hasIdentity'

const DEFAULT_REFRESH_EVERY_MS = 5000

const ignore = (): void => undefined

export interface SyncedFlags {
  refresh(): Promise<void>
  start(): void
  stop(): void
}

/**
 * Keeps the flag `isSynced` of every vault of the window true while the vault is connected to a synced vault,
 * which the conditions of the menus read as `vault.flags.md.numen.tools.sync.isSynced`. Where the list of the
 * synced vaults cannot be read, as before sign-in, no vault is synced.
 *
 * It keeps the flag `hasIdentity` of every vault true while this device has an identity and its sync backend runs,
 * which the conditions of the commands and menus of Numen Sync read, so that none is offered without one. It also tells
 * when the device gains or loses its identity, for the files the window lists as kept in the cloud are listed so only
 * while the identity is there.
 */
export function createSyncedFlags(deps: {
  readonly client: Pick<VaultsClient, 'listVaults' | 'getStatus'>
  readonly flags: VaultFlagsHost
  readonly getVaultIds: () => readonly string[]
  readonly onIdentityChange: () => void
  readonly refreshEveryMs?: number
  readonly timer?: Timer
}): SyncedFlags {
  let hasIdentity: boolean | undefined
  const poller = createPoller({
    timer: deps.timer ?? GLOBAL_TIMER,
    delayMs: deps.refreshEveryMs ?? DEFAULT_REFRESH_EVERY_MS,
    onFail: ignore,
  })

  const readHasIdentity = async (): Promise<boolean> => {
    try {
      return (await deps.client.getStatus(WITHOUT_START)).hasIdentity
    } catch {
      return false
    }
  }

  const refresh = async (): Promise<void> => {
    const connected = new Set<string>()
    try {
      for (const one of (await deps.client.listVaults(WITHOUT_START)).vaults) {
        if (one.state === 'connected') connected.add(one.id)
      }
    } catch {
      connected.clear()
    }
    const found = await readHasIdentity()
    for (const id of deps.getVaultIds()) {
      deps.flags.setFlag(id, IDENTITY_FLAG, found)
      deps.flags.setFlag(id, SYNCED_FLAG, connected.has(id))
    }
    if (found === hasIdentity) return
    hasIdentity = found
    deps.onIdentityChange()
  }

  const keep = async (): Promise<void> => {
    try {
      await refresh()
    } finally {
      poller.runAgain(keep)
    }
  }

  return {
    refresh,
    start: () => poller.start(keep, true),
    stop: poller.stop,
  }
}
