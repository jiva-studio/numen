/**
 * The JSON messages of the vaults service the plugin's backend serves, and the client that calls it.
 * Keys and meaning match the Go messages in backend/api; testdata/api holds the fixtures both sides
 * are tested against.
 */
import { ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'

import { read } from '../../api/call'
import { getErrorText, type t } from '../../lib/t'

type TextKey = Parameters<typeof t>[0]

type VaultState = 'notConnected' | 'connected' | 'copy' | 'received'

/** The one state the sync of a vault, or of all the synced vaults of the device, is shown in. */
export type SyncPhase =
  'none' | 'notSyncing' | 'waiting' | 'updatingKey' | 'paused' | 'conflict' | 'syncing' | 'synced'

type DeletionsDirection = 'send' | 'apply'

export type DeletionsChoice = 'remove' | 'keep'

export interface PausedDeletions {
  readonly id: string
  readonly count: number
  readonly tracked: number
  readonly direction: DeletionsDirection
}

export interface Vault {
  readonly id: string
  readonly name: string
  readonly path: string
  readonly state: VaultState
  readonly phase: SyncPhase
  readonly lastSyncedAt: string
  readonly conflictCount: number
  readonly pausedDeletions?: PausedDeletions | null
  readonly syncedBytes: number
  readonly totalBytes: number
  readonly pendingFiles: number
  readonly onDemandFiles: number
  readonly onDemandBytes: number
  readonly remoteId: string
  readonly problem: string
  readonly failure?: string
  readonly failureParams?: Readonly<Record<string, string>>
}

export interface RemoteVault {
  readonly remoteId: string
  readonly name: string
  readonly isConnected: boolean
  readonly sizeBytes: number
}

type Empty = Record<string, never>

interface ListVaultsResponse {
  readonly vaults: readonly Vault[]
}

interface ListRemoteVaultsResponse {
  readonly vaults: readonly RemoteVault[]
}

interface ConnectVaultRequest {
  readonly vaultId: string
  readonly mode: 'new' | 'existing'
  readonly remoteId?: string
}

interface PreviewConnectRequest {
  readonly vaultId: string
  readonly remoteId: string
}

interface PreviewConnectResponse {
  readonly differCount: number
}

interface ResolveDeletionsRequest {
  readonly vaultId: string
  readonly pauseId: string
  readonly choice: DeletionsChoice
}

interface StopSyncingVaultRequest {
  readonly vaultId: string
  readonly deleteCloudCopy: boolean
}

interface DeleteCloudVaultRequest {
  readonly remoteId: string
}

/**
 * isReachable is false while isSyncChosen is false: the server is not asked before the person chooses Numen Sync.
 * stopReason is the key of the text of the error that stops the sync, empty while none does, and params the
 * values of its parameters.
 */
interface GetStatusResponse {
  readonly hasIdentity: boolean
  readonly isSyncChosen: boolean
  readonly isReachable: boolean
  readonly stopReason: TextKey | ''
  readonly params?: Readonly<Record<string, string>>
  readonly subscriptionChanges: number
  readonly catalogChanges: number
}

/**
 * How a read is made: `startsPlugin: false` reads without starting the backend, which then answers no vault and a
 * status where Numen Sync is not chosen.
 */
interface ReadOptions {
  readonly startsPlugin?: boolean
}

/** The options of a read for a view: it does not start the backend. */
export const WITHOUT_START: ReadOptions = { startsPlugin: false }

/** The status of this device and its vaults, as getStatus and listVaults answer them, and the one phase of all its synced vaults. */
export interface StatusChange {
  readonly status: GetStatusResponse
  readonly phase: SyncPhase
  readonly vaults: readonly Vault[]
}

export interface VaultsClient {
  listVaults(options?: ReadOptions): Promise<ListVaultsResponse>
  listRemoteVaults(): Promise<ListRemoteVaultsResponse>
  getConnectPreview(request: PreviewConnectRequest): Promise<PreviewConnectResponse>
  connectVault(request: ConnectVaultRequest): Promise<void>
  resolveDeletions(request: ResolveDeletionsRequest): Promise<void>
  getStatus(options?: ReadOptions): Promise<GetStatusResponse>
  stopSyncingVault(request: StopSyncingVaultRequest): Promise<void>
  deleteCloudVault(request: DeleteCloudVaultRequest): Promise<void>
}

const NO_IDENTITY: GetStatusResponse = {
  hasIdentity: false,
  isSyncChosen: false,
  isReachable: false,
  stopReason: '',
  subscriptionChanges: 0,
  catalogChanges: 0,
}

const NOT_CHOSEN: GetStatusResponse = { ...NO_IDENTITY, hasIdentity: true }

const NO_VAULTS: ListVaultsResponse = { vaults: [] }

const createFailure = (error: ApiError): Error => new ReportedError(getErrorText(error))

export function createVaultsClient(api: Api): VaultsClient {
  async function call<Req, Res>(method: string, request: Req): Promise<Res> {
    const result = await api.call<Req, Res>(method, request)
    if (!result.ok) throw createFailure(result.error)
    return result.value
  }

  return {
    listVaults: (options) =>
      options?.startsPlugin === false
        ? read<Empty, ListVaultsResponse>(
            api,
            'ListVaults',
            {},
            { ifNoIdentity: NO_VAULTS, ifNotStarted: NO_VAULTS, toError: createFailure },
          )
        : call<Empty, ListVaultsResponse>('ListVaults', {}),
    listRemoteVaults: () => call<Empty, ListRemoteVaultsResponse>('ListRemoteVaults', {}),
    getConnectPreview: (request) =>
      call<PreviewConnectRequest, PreviewConnectResponse>('PreviewConnect', request),
    connectVault: async (request) => {
      await call<ConnectVaultRequest, Empty>('ConnectVault', request)
    },
    resolveDeletions: async (request) => {
      await call<ResolveDeletionsRequest, Empty>('ResolveDeletions', request)
    },
    getStatus: (options) =>
      read<Empty, GetStatusResponse>(
        api,
        'GetStatus',
        {},
        {
          ifNoIdentity: NO_IDENTITY,
          ifNotStarted: NOT_CHOSEN,
          toError: createFailure,
          startsPlugin: options?.startsPlugin !== false,
        },
      ),
    stopSyncingVault: async (request) => {
      await call<StopSyncingVaultRequest, Empty>('StopSyncingVault', request)
    },
    deleteCloudVault: async (request) => {
      await call<DeleteCloudVaultRequest, Empty>('DeleteCloudVault', request)
    },
  }
}

/** The stream of the status of the vaults service. */
export interface StatusClient {
  /**
   * Yields the status and the vaults when the stream opens and each time they change, without starting the backend: the
   * stream of a backend that does not run ends at once with the failure that says why.
   */
  watchStatus(signal: AbortSignal): AsyncGenerator<StatusChange, ApiError | null>
}

export const createStatusClient = (api: Api): StatusClient => ({
  watchStatus: (signal) =>
    api.stream<Empty, StatusChange>('WatchStatus', {}, { signal, startsPlugin: false }),
})
