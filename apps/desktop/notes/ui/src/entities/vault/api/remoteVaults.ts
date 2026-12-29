/**
 * The vaults kept in the cloud, in the shape the window requests them.
 */
import type { RemoteVaultFailure } from '@numen/core-client'
import { getProviderText } from '@numen/plugin-host'
import { formatErrorCodeMessage, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import type { WindowClients } from '@/shared/api/clients'
import { t } from '@/shared/lib/t'
import type { CloudVault, VaultPlace } from '../lib/cloudVault'
import { VAULT_ERROR_CODES } from './vaults'

/** What the window asks of the cloud vaults. A failure carries the sentence the person reads. */
export interface RemoteVaults {
  /** The cloud vaults; none where the cloud is off or out of reach, and a failure with the reason where the provider refuses. */
  list(): Promise<Result<readonly CloudVault[]>>
  suggestPath(name: string, folder?: string): Promise<Result<VaultPlace>>
  /** Starts getting the vault into `path` and answers with the id of the local vault. */
  open(remoteId: string, path: string): Promise<Result<string>>
}

interface Failed {
  readonly ok: false
  readonly error: RemoteVaultFailure
}

/** The capability of the plugin that keeps the cloud vaults. */
const VAULT_PROVIDER = 'vault.provider'

const NOT_LISTED: Result<readonly CloudVault[]> = { ok: true, value: [] }

const describeFailure = ({ code, message, reason }: RemoteVaultFailure): string => {
  const provided = reason && getProviderText(VAULT_PROVIDER, reason.text, reason.params)
  if (provided) return provided
  if (code === undefined) return message
  const error = VAULT_ERROR_CODES[code]
  return error ? t(`vaultErrors.${error}`) : formatErrorCodeMessage(code)
}

const asFailed = ({ error }: Failed): Result<never> => ({
  ok: false,
  error: describeFailure(error),
})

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
      if (answer.ok) return { ok: true, value: answer.value }
      return answer.error.error === 'unavailable' ? asFailed(answer) : NOT_LISTED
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
