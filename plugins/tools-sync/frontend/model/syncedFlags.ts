import { watch } from 'vue'
import type { VaultFlagsHost } from '@numen/plugin-sdk'
import type { StatusStore } from './statusStore'

const SYNCED_FLAG = 'isSynced'
const IDENTITY_FLAG = 'hasIdentity'

export interface SyncedFlags {
  stop(): void
}

/**
 * Keeps the flag `isSynced` of every vault of the window true while the vault is connected to a synced vault,
 * which the conditions of the menus read as `vault.flags.md.numen.tools.sync.isSynced`.
 *
 * It keeps the flag `hasIdentity` of every vault true while this device has an identity, which the conditions of the
 * commands and menus of Numen Sync read, so that none is offered without one. It also tells when the device gains or
 * loses its identity, for the files the window lists as kept in the cloud are listed so only while the identity is there.
 *
 * The flags follow the status store of the window and the vaults of the window, and a flag is set only when its value
 * changes. Until the store first hears the status no flag is set.
 */
export function createSyncedFlags(deps: {
  readonly store: Pick<StatusStore, 'change'>
  readonly flags: VaultFlagsHost
  readonly getVaultIds: () => readonly string[]
  readonly onVaultsChange: (listener: () => void) => () => void
  readonly onIdentityChange: () => void
}): SyncedFlags {
  const values = new Map<string, boolean>()
  let hasIdentity: boolean | undefined

  const setFlag = (vaultId: string, key: string, value: boolean): void => {
    const name = `${vaultId}\n${key}`
    if (values.get(name) === value) return
    values.set(name, value)
    deps.flags.setFlag(vaultId, key, value)
  }

  const apply = (): void => {
    const change = deps.store.change.value
    if (change === undefined) return
    const found = change.status.hasIdentity
    const connected = new Set(
      change.vaults.filter((one) => one.state === 'connected').map((one) => one.id),
    )
    for (const id of deps.getVaultIds()) {
      setFlag(id, IDENTITY_FLAG, found)
      setFlag(id, SYNCED_FLAG, connected.has(id))
    }
    if (found === hasIdentity) return
    hasIdentity = found
    deps.onIdentityChange()
  }

  const stopStatus = watch(deps.store.change, apply, { immediate: true, flush: 'sync' })
  const stopVaults = deps.onVaultsChange(apply)
  return {
    stop: () => {
      stopStatus()
      stopVaults()
    },
  }
}
