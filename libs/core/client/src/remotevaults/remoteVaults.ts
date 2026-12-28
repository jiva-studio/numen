/**
 * The vaults a plugin keeps remotely: listed next to the local vaults, and opened in a new local folder
 * with one call.
 */
import { Code, ConnectError, createClient, type Client, type Transport } from '@connectrpc/connect'
import {
  ErrorCode as ProtoErrorCode,
  type RemoteVault as ProtoRemoteVault,
  RemoteVaultService,
} from '@numen/protocol'
import {
  asFailure,
  asValue,
  formatErrorCodeMessage,
  formatErrorMessage,
  type Failure,
  type Result,
} from '@numen/result'

/** A vault a plugin keeps remotely. */
export interface RemoteVault {
  readonly remoteId: string
  readonly name: string
  readonly sizeBytes: number
  readonly vaultId: string
}

/** Where a new vault of a name goes. */
export interface VaultPathSuggestion {
  readonly folder: string
  readonly path: string
  readonly isTaken: boolean
}

/** Why a call of the remote vaults failed. */
export type RemoteVaultErrorCode = 'invalidPath' | 'unavailable' | 'failed'

/** A failure with the reason the core gives, and `code` where the core answered one. */
export interface RemoteVaultFailure extends Failure<RemoteVaultErrorCode> {
  readonly code?: ProtoErrorCode
}

/** The calls of RemoteVaultService the remote vaults are managed through. */
export type RemoteVaultCalls = Pick<
  Client<typeof RemoteVaultService>,
  'listRemoteVaults' | 'suggestVaultPath' | 'openRemoteVault' | 'removeVaultCopy'
>

/** The remote vaults of the application. */
export interface RemoteVaultRpc {
  /** Lists the remote vaults. A provider that is off or not installed gives an empty list. */
  listRemoteVaults(): Promise<Result<readonly RemoteVault[], RemoteVaultFailure>>
  /** Where a vault of `name` goes: in `folder` when given, else in the folder for new vaults. */
  suggestVaultPath(
    name: string,
    folder?: string,
  ): Promise<Result<VaultPathSuggestion, RemoteVaultFailure>>
  /** Makes the folder at the path, registers it as a vault, connects the remote vault and returns the vault id. */
  openRemoteVault(remoteId: string, path: string): Promise<Result<string, RemoteVaultFailure>>
  /**
   * Removes from this device the vault a remote vault is connected to: disconnects it, deletes its folder and takes it
   * off the list. The remote vault stays. The vault the window shows and a vault with changes the remote vault does not
   * hold are refused, and nothing changes.
   */
  removeVaultCopy(vaultId: string): Promise<Result<undefined, RemoteVaultFailure>>
}

const readVault = (vault: ProtoRemoteVault): RemoteVault => ({
  remoteId: vault.remoteId,
  name: vault.name,
  sizeBytes: Number(vault.sizeBytes),
  vaultId: vault.vaultId,
})

const readFailure = (thrown: unknown): RemoteVaultFailure => {
  const failure = ConnectError.from(thrown)
  const message = formatErrorMessage(thrown)
  switch (failure.code) {
    case Code.InvalidArgument:
      return { error: 'invalidPath', message }
    case Code.FailedPrecondition:
    case Code.Unavailable:
      return { error: 'unavailable', message }
    default:
      return { error: 'failed', message }
  }
}

const readOpenError = (code: ProtoErrorCode, detail: string): RemoteVaultFailure => {
  const message = detail || formatErrorCodeMessage(code)
  switch (code) {
    case ProtoErrorCode.INVALID:
    case ProtoErrorCode.VAULT_OVERLAPS:
    case ProtoErrorCode.UNREADABLE:
    case ProtoErrorCode.VAULT_COPY:
      return { error: 'invalidPath', message, code }
    case ProtoErrorCode.UNAVAILABLE:
      return { error: 'unavailable', message, code }
    default:
      return { error: 'failed', message, code }
  }
}

const answer = async <T>(call: () => Promise<T>): Promise<Result<T, RemoteVaultFailure>> => {
  try {
    return asValue(await call())
  } catch (thrown) {
    return asFailure(readFailure(thrown))
  }
}

/** The remote vaults managed through a RemoteVaultService client. */
export const createRemoteVaultClient = (calls: RemoteVaultCalls): RemoteVaultRpc => ({
  listRemoteVaults: async () =>
    answer(async () => (await calls.listRemoteVaults({})).vaults.map(readVault)),
  suggestVaultPath: async (name, folder) =>
    answer(async () => {
      const suggestion = await calls.suggestVaultPath({ name, folder: folder ?? '' })
      return { folder: suggestion.folder, path: suggestion.path, isTaken: suggestion.isTaken }
    }),
  openRemoteVault: async (remoteId, path) => {
    try {
      const response = await calls.openRemoteVault({ remoteId, path })
      if (response.error !== ProtoErrorCode.UNSPECIFIED) {
        return asFailure(readOpenError(response.error, response.detail))
      }
      return asValue(response.vaultId)
    } catch (thrown) {
      return asFailure(readFailure(thrown))
    }
  },
  removeVaultCopy: async (vaultId) => {
    try {
      const response = await calls.removeVaultCopy({ vaultId })
      if (response.error !== ProtoErrorCode.UNSPECIFIED) {
        return asFailure(readOpenError(response.error, response.detail))
      }
      return asValue(undefined)
    } catch (thrown) {
      return asFailure(readFailure(thrown))
    }
  },
})

/** The remote vaults, called over the transport. */
export const createRemoteVaultRpc = (transport: Transport): RemoteVaultRpc =>
  createRemoteVaultClient(createClient(RemoteVaultService, transport))
