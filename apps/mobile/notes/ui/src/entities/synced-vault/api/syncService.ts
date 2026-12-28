/**
 * The calls of the phone to the Numen Sync plugin: the synced vaults of the account, connecting the vault of the
 * phone to one of them or as a new one, and the status of the sync.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import type { ConnectRequest, RemoteVault, SyncStatus } from '../lib/syncedVault'
import { getConnectProblem } from '../lib/connectProblem'
import { getListingProblem } from '../lib/listingProblem'
import { readDifferCount, readRemoteVaults, readStatusChange } from './wire'

export interface SyncApi {
  listRemoteVaults(): Promise<Result<readonly RemoteVault[], string>>
  /** How many notes of the vault of the phone have another text in the synced vault. */
  getConnectPreview(vaultId: string, remoteId: string): Promise<Result<number, string>>
  /** The failure is the reason alone, for a caller that names what did not work. */
  connectVault(request: ConnectRequest): Promise<Result<undefined, string>>
  /** Yields each status until the stream ends; returns why it failed, or null. */
  watchStatus(signal: AbortSignal): AsyncGenerator<SyncStatus, string | null>
}

export function createSyncApi(
  plugins: PluginCaller,
  service: string,
  getVaultId: () => string,
): SyncApi {
  return {
    async listRemoteVaults() {
      const answer = await plugins.call<object, unknown>(service, 'ListRemoteVaults', {})
      return answer.ok
        ? asValue(readRemoteVaults(answer.value))
        : asFailure(getListingProblem(getFailureText(service, answer.error)))
    },

    async getConnectPreview(vaultId, remoteId) {
      const answer = await plugins.call<object, unknown>(service, 'PreviewConnect', {
        vaultId,
        remoteId,
      })
      return answer.ok
        ? asValue(readDifferCount(answer.value))
        : asFailure(getConnectProblem(getFailureText(service, answer.error)))
    },

    async connectVault(request) {
      const answer = await plugins.call<ConnectRequest, unknown>(service, 'ConnectVault', request)
      return answer.ok ? asValue(undefined) : asFailure(getFailureText(service, answer.error))
    },

    async *watchStatus(signal) {
      const stream = plugins.stream<object, unknown>(service, 'WatchStatus', {}, signal)
      for (;;) {
        const next = await stream.next()
        if (next.done === true)
          return next.value === null ? null : getFailureText(service, next.value)
        yield readStatusChange(next.value, getVaultId())
      }
    },
  }
}
