/**
 * The calls of the phone to the Numen Sync plugin: the synced vaults of the account, connecting the vault of the
 * phone to one of them or as a new one, and the status of the sync.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { getPluginText } from '@numen/plugin-host'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller, PluginFailure } from '@/shared/api/pluginService'
import { shareStream } from '@/shared/api/shareStream'
import type { ConnectRequest, RemoteVault, SyncStatus, VaultLink } from '../lib/syncedVault'
import type { SyncedDataEntry } from '../lib/syncedData'
import { getConnectProblem } from '../lib/connectProblem'
import { getListingProblem } from '../lib/listingProblem'
import {
  readDifferCount,
  readRemoteVaults,
  readStatusChange,
  readSyncedData,
  readVaultLink,
} from './wire'

export interface SyncApi {
  listRemoteVaults(): Promise<Result<readonly RemoteVault[], string>>
  /** How many notes of the vault of the phone have another text in the synced vault. */
  getConnectPreview(vaultId: string, remoteId: string): Promise<Result<number, string>>
  /** The failure is the reason alone, for a caller that names what did not work. */
  connectVault(request: ConnectRequest): Promise<Result<undefined, string>>
  /** How a vault of the phone stands to the synced vaults, undefined for one Numen Sync does not list. */
  getVaultLink(vaultId: string): Promise<Result<VaultLink | undefined, string>>
  /** Ends the sync of a vault on this phone. Its notes and its synced vault stay. */
  stopSyncingVault(vaultId: string): Promise<Result<undefined, string>>
  /** What syncs beside the notes, with its switches on this phone. */
  listSyncedData(): Promise<Result<readonly SyncedDataEntry[], string>>
  setSyncedData(owner: string, id: string, isOn: boolean): Promise<Result<undefined, string>>
  /** Yields each status until the stream ends, over one stream for all callers; returns why it failed, or null. */
  watchStatus(signal: AbortSignal): AsyncGenerator<SyncStatus, string | null>
}

export function createSyncApi(
  plugins: PluginCaller,
  service: string,
  getVaultId: () => string,
): SyncApi {
  const followStatus = shareStream<unknown, PluginFailure | null>((signal) =>
    plugins.stream<object, unknown>(service, 'WatchStatus', {}, signal),
  )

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

    async getVaultLink(vaultId) {
      const answer = await plugins.call<object, unknown>(service, 'ListVaults', {})
      return answer.ok
        ? asValue(readVaultLink(answer.value, vaultId))
        : asFailure(getFailureText(service, answer.error))
    },

    async stopSyncingVault(vaultId) {
      const answer = await plugins.call<object, unknown>(service, 'StopSyncingVault', {
        vaultId,
        deleteCloudCopy: false,
      })
      return answer.ok ? asValue(undefined) : asFailure(getFailureText(service, answer.error))
    },

    async listSyncedData() {
      const answer = await plugins.call<object, unknown>(service, 'ListSyncedData', {})
      return answer.ok
        ? asValue(readSyncedData(answer.value))
        : asFailure(getFailureText(service, answer.error))
    },

    async setSyncedData(owner, id, isOn) {
      const answer = await plugins.call<object, unknown>(service, 'SetSyncedData', {
        owner,
        id,
        isOn,
      })
      return answer.ok ? asValue(undefined) : asFailure(getFailureText(service, answer.error))
    },

    async *watchStatus(signal) {
      const stream = followStatus(signal)
      for (;;) {
        const next = await stream.next()
        if (next.done === true) return next.value ? getFailureText(service, next.value) : null
        yield readStatusChange(next.value, getVaultId(), (message, params) =>
          getPluginText(service, message, params),
        )
      }
    },
  }
}
