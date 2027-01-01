/**
 * The vaults of the phone over the vault, vaults and remote vault services. Every vault the person makes is a
 * folder in `vaults` under `dir`, the folder of the core: the one folder the core takes new vaults in.
 */
import { Code, ConnectError } from '@connectrpc/connect'
import { shallowRef } from 'vue'
import { NOTE_ERROR_CODE, type RemoteVaultFailure } from '@numen/core-client'
import { getProviderText } from '@numen/plugin-host'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause, formatError, logFailure } from '@/shared/api/errors'
import { t, type TextKey } from '@/shared/lib/t'
import type { SyncedVault, SyncedVaults, Vault, VaultApi } from '../lib/vault'

/** The capability of the plugin that keeps the synced vaults. */
const VAULT_PROVIDER = 'vault.provider'

type VaultClients = Pick<MobileClients, 'vault' | 'vaults' | 'remoteVaults'>

/** Why the core refused a vault, for the codes whose shared text is about a note. */
const VAULT_CLAUSES: Readonly<Partial<Record<number, TextKey>>> = {
  [NOTE_ERROR_CODE.UNREADABLE]: 'vaults.folderUnreadable',
  [NOTE_ERROR_CODE.INVALID]: 'vaults.folderInvalid',
  [NOTE_ERROR_CODE.NOT_FOUND]: 'vaults.missing',
  [NOTE_ERROR_CODE.ALREADY_EXISTS]: 'vaults.nameTaken',
}

function formatVaultClause(errorCode: number): string {
  const key = VAULT_CLAUSES[errorCode]
  return key ? t(key) : formatCodeClause(errorCode)
}

function readRefusal(answered: { error: number; detail: string }): Result<undefined, string> {
  if (!answered.error) return asValue(undefined)
  logFailure(answered.detail)
  return asFailure(formatVaultClause(answered.error))
}

function formatRemoteFailure({ error, message, code, reason }: RemoteVaultFailure): string {
  const provided = reason && getProviderText(VAULT_PROVIDER, reason.text, reason.params)
  if (provided) return provided
  if (code === undefined && error === 'failed') return message
  logFailure(reason?.text ?? message)
  if (code !== undefined) return formatVaultClause(code)
  return formatError(
    new ConnectError('', error === 'invalidPath' ? Code.InvalidArgument : Code.FailedPrecondition),
  )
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

function createSyncedListing(
  remote: VaultClients['remoteVaults'],
  getServer: () => string | undefined,
) {
  const known = shallowRef<SyncedVaults>()
  let scope = ''
  let generation = 0

  function clear(): void {
    generation++
    known.value = undefined
    scope = ''
  }

  function getScope(account: string): string {
    const server = getServer()
    return account && server !== undefined ? JSON.stringify([account, server]) : ''
  }

  function getCatalog(account: string): SyncedVaults | undefined {
    return getScope(account) === scope ? known.value : undefined
  }

  async function list(account: string): Promise<Result<SyncedVaults, string>> {
    const current = getScope(account)
    if (scope !== current) clear()
    if (!current) return asValue({ away: [], syncingIds: [] })
    scope = current
    const request = ++generation
    const listed = await remote.listRemoteVaults()
    if (request !== generation) {
      return asFailure(t('problems.syncProblemReason'))
    }
    if (current !== getScope(account)) {
      clear()
      return asFailure(t('problems.syncProblemReason'))
    }
    if (!listed.ok) {
      if (listed.error.reason) clear()
      return asFailure(formatRemoteFailure(listed.error))
    }
    const value = {
      away: listed.value
        .filter((one) => one.vaultId === '')
        .map((one): SyncedVault => ({ remoteId: one.remoteId, name: one.name })),
      syncingIds: listed.value.filter((one) => one.vaultId !== '').map((one) => one.vaultId),
    }
    known.value = value
    return asValue(value)
  }

  async function open(remoteId: string, path: string): Promise<Result<string, string>> {
    const request = generation
    const opened = await remote.openRemoteVault(remoteId, path)
    if (!opened.ok) return asFailure(formatRemoteFailure(opened.error))
    const previous = known.value
    if (!previous || request !== generation) return opened
    generation++
    known.value = {
      away: previous.away.filter((one) => one.remoteId !== remoteId),
      syncingIds: [...new Set([...previous.syncingIds, opened.value])],
    }
    return opened
  }

  return { list, getCatalog, clear, open }
}

/** The calls of the vaults over `clients`. A refusal of the provider of the synced vaults is given in its own words. */
export function createVaultApi(
  clients: VaultClients,
  dir: string,
  getServer: () => string | undefined = () => '',
): VaultApi {
  const cloudVaults = createSyncedListing(clients.remoteVaults, getServer)
  const vaultsFolder = `${dir.replace(/\/+$/, '')}/vaults`
  async function suggestPath(name: string): Promise<Result<string, string>> {
    const suggested = await clients.remoteVaults.suggestVaultPath(name, vaultsFolder)
    return suggested.ok
      ? asValue(suggested.value.path)
      : asFailure(formatRemoteFailure(suggested.error))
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

    synced: cloudVaults,

    async openVault(id) {
      const opened = await answer(() => clients.vaults.openVault({ id }), formatCallClause)
      return opened.ok ? readRefusal(opened.value) : opened
    },

    async createVault(name) {
      const path = await suggestPath(name)
      if (!path.ok) return path
      const added = await answer(() => clients.vaults.addVault({ path: path.value, name }))
      if (!added.ok) return added
      const { vault, error, detail } = added.value
      if (!error && vault !== undefined) return asValue(vault.id)
      logFailure(detail)
      return asFailure(formatVaultClause(error))
    },

    async createSyncedVault(vault) {
      const path = await suggestPath(vault.name)
      if (!path.ok) return path
      return cloudVaults.open(vault.remoteId, path.value)
    },

    async renameVault(id, name) {
      const renamed = await answer(() => clients.vaults.renameVault({ id, name }), formatCallClause)
      return renamed.ok ? readRefusal(renamed.value) : renamed
    },

    async removeVault(id, isSynced) {
      if (isSynced) {
        const removed = await clients.remoteVaults.removeVaultCopy(id)
        return removed.ok ? removed : asFailure(formatRemoteFailure(removed.error))
      }
      const deleted = await answer(
        () => clients.vaults.removeVault({ id, isFolderTrashed: true }),
        formatCallClause,
      )
      return deleted.ok ? readRefusal(deleted.value) : deleted
    },
  }
}
