import { runInBackground } from '@numen/ui'
import type { VaultFlagsHost } from '@numen/plugin-sdk'
import type { VaultsClient } from '../api/vaults'

const SYNCED_FLAG = 'isSynced'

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
 * It also tells when this device gains or loses its identity, for the files the window lists as kept in the cloud
 * are listed so only while the identity is there.
 */
export function createSyncedFlags(deps: {
  readonly client: Pick<VaultsClient, 'listVaults' | 'getStatus'>
  readonly flags: VaultFlagsHost
  readonly getVaultIds: () => readonly string[]
  readonly onIdentityChange: () => void
  readonly refreshEveryMs?: number
}): SyncedFlags {
  let timer: ReturnType<typeof setInterval> | undefined
  let hasIdentity: boolean | undefined

  const readHasIdentity = async (): Promise<boolean> => {
    try {
      return (await deps.client.getStatus()).hasIdentity
    } catch {
      return false
    }
  }

  const refresh = async (): Promise<void> => {
    const connected = new Set<string>()
    try {
      for (const one of (await deps.client.listVaults()).vaults) {
        if (one.state === 'connected') connected.add(one.id)
      }
    } catch {
      connected.clear()
    }
    for (const id of deps.getVaultIds()) deps.flags.setFlag(id, SYNCED_FLAG, connected.has(id))
    const found = await readHasIdentity()
    if (found === hasIdentity) return
    hasIdentity = found
    deps.onIdentityChange()
  }

  return {
    refresh,
    start: () => {
      runInBackground(refresh(), ignore)
      timer = setInterval(
        () => runInBackground(refresh(), ignore),
        deps.refreshEveryMs ?? DEFAULT_REFRESH_EVERY_MS,
      )
    },
    stop: () => {
      clearInterval(timer)
      timer = undefined
    },
  }
}
