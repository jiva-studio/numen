/**
 * The calls of the phone to the Numen Sync plugin: the synced vaults of the account, connecting the vault of the
 * phone to one of them or as a new one, and the status of the sync.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import type { PluginCaller } from '@/shared/api/pluginService'
import type { ConnectRequest, RemoteVault, SyncStatus } from '../lib/syncedVault'
import { WORDS } from '../words'
import { readDifferCount, readRemoteVaults, readStatusChange } from './wire'

/** The service the Numen Sync plugin declares. */
const SYNC_SERVICE = 'md.numen.tools.sync'

export interface SyncApi {
  listRemoteVaults(): Promise<Result<readonly RemoteVault[], string>>
  /** How many notes of the vault of the phone have another text in the synced vault. */
  previewConnect(vaultId: string, remoteId: string): Promise<Result<number, string>>
  connectVault(request: ConnectRequest): Promise<Result<undefined, string>>
  /** Yields each status until the stream ends; returns why it failed, or null. */
  watchStatus(signal: AbortSignal): AsyncGenerator<SyncStatus, string | null>
}

export function createSyncApi(plugins: PluginCaller): SyncApi {
  return {
    async listRemoteVaults() {
      const answer = await plugins.call<object, unknown>(SYNC_SERVICE, 'ListRemoteVaults', {})
      return answer.ok ? asValue(readRemoteVaults(answer.value)) : asFailure(WORDS.cloudNotListed(answer.error.message))
    },

    async previewConnect(vaultId, remoteId) {
      const answer = await plugins.call<object, unknown>(SYNC_SERVICE, 'PreviewConnect', { vaultId, remoteId })
      return answer.ok ? asValue(readDifferCount(answer.value)) : asFailure(WORDS.notConnected(answer.error.message))
    },

    async connectVault(request) {
      const answer = await plugins.call<ConnectRequest, unknown>(SYNC_SERVICE, 'ConnectVault', request)
      return answer.ok ? asValue(undefined) : asFailure(WORDS.notConnected(answer.error.message))
    },

    async *watchStatus(signal) {
      const stream = plugins.stream<object, unknown>(SYNC_SERVICE, 'WatchStatus', {}, signal)
      for (;;) {
        const next = await stream.next()
        if (next.done === true) return next.value === null ? null : next.value.message
        yield readStatusChange(next.value)
      }
    },
  }
}
