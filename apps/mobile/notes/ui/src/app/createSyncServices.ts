import { createSyncApi, createSyncedData, createVaultSync } from '@/entities/synced-vault'
import type { startCore } from '@/shared/api/clients'
import type { DevicePreferences } from '@/shared/api/devicePreferences'

/** The calls to Numen Sync, what syncs beside the notes, and the switch of the sync of a vault. */
export function createSyncServices(
  core: Pick<Awaited<ReturnType<typeof startCore>>, 'plugins' | 'syncService'>,
  getVaultId: () => string,
  storage: DevicePreferences,
) {
  const sync = createSyncApi(core.plugins, core.syncService, getVaultId)
  return {
    sync,
    syncedData: createSyncedData(sync),
    vaultSync: createVaultSync(sync, storage),
  }
}

export type SyncServices = ReturnType<typeof createSyncServices>
