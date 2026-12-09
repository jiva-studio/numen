/**
 * The vaults kept in the cloud, in the shape the window requests them.
 */
import type { Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import type { WindowClients } from '@/shared/api/clients'
import type { CloudVault, VaultPlace } from '../lib/cloudVault'

/** The cloud vaults, and the reason the provider gives when it refuses to list them, empty otherwise. */
export interface CloudList {
  readonly vaults: readonly CloudVault[]
  readonly problem: string
}

/** What the window asks of the cloud vaults. A failure carries the sentence the person reads. */
export interface RemoteVaults {
  /** The cloud vaults; none where the cloud is off or out of reach, and none with the reason where the provider refuses. */
  list(): Promise<CloudList>
  suggestPath(name: string, folder?: string): Promise<Result<VaultPlace>>
  /** Starts getting the vault into `path` and answers with the id of the local vault. */
  open(remoteId: string, path: string): Promise<Result<string>>
}

interface Failed {
  readonly ok: false
  readonly error: { readonly message: string }
}

const NOT_LISTED: CloudList = { vaults: [], problem: '' }

const asFailed = (failure: Failed): Result<never> => ({ ok: false, error: failure.error.message })

const guard = async <T>(call: () => Promise<Result<T>>): Promise<Result<T>> => {
  try {
    return await call()
  } catch (error) {
    return { ok: false, error: formatError(error) }
  }
}

/** The cloud vaults over `client`. */
export const createRemoteVaults = (client: WindowClients['remoteVaults']): RemoteVaults => ({
  list: async () => {
    try {
      const answer = await client.listRemoteVaults()
      if (answer.ok) return { vaults: answer.value, problem: '' }
      return {
        vaults: [],
        problem: answer.error.error === 'unavailable' ? answer.error.message : '',
      }
    } catch {
      return NOT_LISTED
    }
  },
  suggestPath: (name, folder) =>
    guard<VaultPlace>(async () => {
      const answer = await client.suggestVaultPath(name, folder)
      if (!answer.ok) return asFailed(answer)
      const place = answer.value
      return {
        ok: true,
        value: { folder: place.folder, path: place.path, isTaken: place.isTaken },
      }
    }),
  open: (remoteId, path) =>
    guard<string>(async () => {
      const answer = await client.openRemoteVault(remoteId, path)
      if (!answer.ok) return asFailed(answer)
      return { ok: true, value: answer.value }
    }),
})
