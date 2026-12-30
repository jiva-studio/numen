import { createSyncApi, type SyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch } from '@/shared/testing/pluginFetch'
import { SYNC_SERVICE, createStatusChange, createWireVault, type WireVault } from '@/shared/testing/syncWire'

/** The status Numen Sync gives of one vault, read through the real calls: each stream opened tells how the vault is. */
export function createStorySyncStatus(
  vaultId: string,
  vault: Partial<WireVault>,
): Pick<SyncApi, 'watchStatus'> {
  const plugin = createPluginFetch()
  const openStream: typeof fetch = async (input, init) => {
    const response = await plugin.fetch(input, init)
    plugin.streams.at(-1)?.send(createStatusChange({ vaults: [createWireVault({ id: vaultId, ...vault })] }))
    return response
  }
  return createSyncApi(
    createPluginCaller('http://127.0.0.1:41234', 't0ken', openStream),
    SYNC_SERVICE,
    () => vaultId,
  )
}
