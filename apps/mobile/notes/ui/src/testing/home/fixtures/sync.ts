/**
 * Numen Sync on the phone of the stories: the Sync plugin answers through `fetch` as in the tests of the Sync screen,
 * and the account has the notebook as a synced vault.
 */
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import { createPluginFetch } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID, SYNC_SERVICE, createRemoteVault } from '@/shared/testing/syncWire'

export function createStorySync() {
  const plugin = createPluginFetch({
    ListRemoteVaults: { vaults: [createRemoteVault('Notebook', true)] },
  })
  return {
    sync: createSyncApi(
      createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch),
      SYNC_SERVICE,
      () => PHONE_VAULT_ID,
    ),
    words: createRecoveryWordsApi(),
  }
}
