/**
 * The calls the vaults of the phone make to the core, answered as a test says, and the vaults both sides name in them.
 */
import { Code, ConnectError } from '@connectrpc/connect'
import { createCoreHandlerTransport, type CoreAnswers } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'

type ServiceAnswers<Name extends keyof CoreAnswers> = NonNullable<CoreAnswers[Name]>

/** How a test answers each call. A call left out is unimplemented, which rejects it. */
export type VaultAnswers = Pick<ServiceAnswers<'vault'>, 'getVaultState'> &
  Pick<
    ServiceAnswers<'vaultsService'>,
    'listVaults' | 'openVault' | 'addVault' | 'renameVault' | 'removeVault'
  > &
  ServiceAnswers<'remoteVaults'> &
  Pick<ServiceAnswers<'identity'>, 'getIdentity'>

/** The answer of one call, for a mock that records what was sent. */
export type VaultAnswer<Name extends keyof VaultAnswers> = NonNullable<VaultAnswers[Name]>

export const createScriptedVaultClients = (answers: VaultAnswers) =>
  createMobileClients(createCoreHandlerTransport(answers))

/** The answer of a core that has closed its index of the vaults. */
export const failWithClosedIndex = (): never => {
  throw new ConnectError('the vault index is closed', Code.FailedPrecondition)
}

/** The folder the phone makes its vaults in, under `/data`, the folder of the core. */
export const VAULTS_FOLDER = '/data/vaults'

/** The first vault of the phone, which the core makes outside the folder of the others. */
export const FIRST = { id: 'vault-1', name: 'numen', path: '/data/vault' } as const

export const GARDEN = {
  id: 'vault-2',
  name: 'Garden',
  path: `${VAULTS_FOLDER}/Garden`,
} as const

/** A synced vault that is not on the phone. */
export const BOOKS = { remoteId: 'remote-Books', name: 'Books', vaultId: '' } as const

/** The synced vault the vault Garden of the phone is connected to. */
export const SYNCED_GARDEN = {
  remoteId: 'remote-Garden',
  name: 'Garden',
  vaultId: GARDEN.id,
} as const
