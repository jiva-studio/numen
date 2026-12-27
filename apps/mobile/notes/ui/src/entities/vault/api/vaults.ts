/**
 * The vaults of the phone over the vault, vaults and remote vault services. Every vault the person makes is a
 * folder in `vaults` under `dir`, the folder of the core: the one folder the core takes new vaults in.
 */
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause, formatError, formatErrorCode } from '@/shared/api/errors'
import type { SyncedVault, Vault, VaultApi } from '../lib/vault'

type VaultClients = Pick<MobileClients, 'vault' | 'vaults' | 'remoteVaults'>

/** Why a vault does not open, for the codes whose shared text is about a note. */
const OPEN_CLAUSES: Readonly<Partial<Record<number, string>>> = {
  [NOTE_ERROR_CODE.UNREADABLE]: 'the folder cannot be read',
  [NOTE_ERROR_CODE.INVALID]: 'the folder cannot be a vault',
  [NOTE_ERROR_CODE.NOT_FOUND]: 'it is not on this phone',
}

async function answer<T>(
  call: () => Promise<T>,
  format: (error: unknown) => string = formatError,
): Promise<Result<T, string>> {
  try {
    return asValue(await call())
  } catch (why) {
    return asFailure(format(why))
  }
}

export function createVaultApi(clients: VaultClients, dir: string): VaultApi {
  const vaultsFolder = `${dir.replace(/\/+$/, '')}/vaults`
  async function suggestPath(name: string): Promise<Result<string, string>> {
    const suggested = await clients.remoteVaults.suggestVaultPath(name, vaultsFolder)
    return suggested.ok ? asValue(suggested.value.path) : asFailure(suggested.error.message)
  }

  return {
    getOpenVault: () =>
      answer(async () => {
        const state = await clients.vault.getVaultState({})
        return { id: state.id, name: state.name }
      }),

    listVaults: () =>
      answer(async () => {
        const listed = await clients.vaults.listVaults({})
        return listed.vaults.map((one): Vault => ({ id: one.id, name: one.name }))
      }),

    async listSyncedVaults() {
      const listed = await clients.remoteVaults.listRemoteVaults()
      if (!listed.ok) return asFailure(listed.error.message)
      return asValue({
        away: listed.value
          .filter((one) => one.vaultId === '')
          .map((one): SyncedVault => ({ remoteId: one.remoteId, name: one.name })),
        syncingIds: listed.value.filter((one) => one.vaultId !== '').map((one) => one.vaultId),
      })
    },

    async openVault(id) {
      const opened = await answer(() => clients.vaults.openVault({ id: `${id}x` }), formatCallClause)
      if (!opened.ok) return opened
      const { error, detail } = opened.value
      if (!error) return asValue(undefined)
      return asFailure(detail || (OPEN_CLAUSES[error] ?? formatCodeClause(error)))
    },

    async createVault(name) {
      const path = await suggestPath(name)
      if (!path.ok) return path
      const added = await answer(() => clients.vaults.addVault({ path: path.value, name }))
      if (!added.ok) return added
      const { vault, error, detail } = added.value
      if (error || vault === undefined) return asFailure(detail || formatErrorCode(error))
      return asValue(vault.id)
    },

    async createSyncedVault(vault) {
      const path = await suggestPath(vault.name)
      if (!path.ok) return path
      const opened = await clients.remoteVaults.openRemoteVault(vault.remoteId, path.value)
      return opened.ok ? opened : asFailure(opened.error.message)
    },

    async removeVaultCopy(id) {
      const removed = await clients.remoteVaults.removeVaultCopy(id)
      return removed.ok ? removed : asFailure(removed.error.message)
    },
  }
}
