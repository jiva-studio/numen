/**
 * The vaults of the phone: listing them, opening one, making a new one, making one of a synced vault and removing one.
 * The switch runs over the real vault and identity calls; each test sets the answers of the core and checks the calls
 * sent to it.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Code, ConnectError } from '@connectrpc/connect'
import { asFailure } from '@numen/result'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { createIdentityApi } from '@/entities/identity'
import { createVaultApi, type Vault } from '@/entities/vault'
import { createWireIdentity } from '@/shared/testing/identityWire'
import {
  BOOKS,
  FIRST,
  GARDEN,
  SYNCED_GARDEN,
  VAULTS_FOLDER,
  createScriptedVaultClients,
  failWithClosedIndex,
  type VaultAnswer,
} from '@/shared/testing/vaultsWire'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { getVaultSections } from '../lib/sections'
import { useVaultSwitch } from './useVaultSwitch'

const IDENTITY = createWireIdentity()
const dropListing = (): never => {
  throw new ConnectError('connection reset', Code.Unavailable)
}
const NOT_CONNECTED = 'the vault is not connected to a synced vault'
const NEW_VAULT = { id: 'vault-3', name: 'Vault', path: `${VAULTS_FOLDER}/Vault 2` }

beforeEach(() => {
  setPluginLocales(
    [
      {
        id: 'org.example.cloud',
        capabilities: ['vault.provider'],
        locales: { en: JSON.stringify({ 'error.notConnected': NOT_CONNECTED }) },
      },
    ],
    createTranslator,
  )
})

afterEach(() => setPluginLocales([], createTranslator))

function scriptCore() {
  return {
    getVaultState: vi.fn<VaultAnswer<'getVaultState'>>(() => FIRST),
    listVaults: vi.fn<VaultAnswer<'listVaults'>>(() => ({ vaults: [FIRST, GARDEN] })),
    openVault: vi.fn<VaultAnswer<'openVault'>>(() => ({})),
    suggestVaultPath: vi.fn<VaultAnswer<'suggestVaultPath'>>(() => ({
      folder: VAULTS_FOLDER,
      path: NEW_VAULT.path,
      isTaken: true,
    })),
    addVault: vi.fn<VaultAnswer<'addVault'>>(() => ({ vault: NEW_VAULT })),
    listRemoteVaults: vi.fn<VaultAnswer<'listRemoteVaults'>>(() => ({ vaults: [] })),
    openRemoteVault: vi.fn<VaultAnswer<'openRemoteVault'>>(() => ({ vaultId: NEW_VAULT.id })),
    removeVaultCopy: vi.fn<VaultAnswer<'removeVaultCopy'>>(() => ({})),
    getIdentity: vi.fn<VaultAnswer<'getIdentity'>>(() => ({ identity: IDENTITY })),
  }
}

type Core = ReturnType<typeof scriptCore>

function switchVaults(core: Core) {
  const clients = createScriptedVaultClients(core)
  const opened: Vault[] = []
  const failures: ActionFailure[] = []
  const vaults = useVaultSwitch(
    createVaultApi(clients, '/data'),
    createIdentityApi(clients.identity),
    (vault) => opened.push(vault),
    (failure) => failures.push(failure),
  )
  return { vaults, opened, failures }
}

async function loadVaults(core: Core) {
  const switching = switchVaults(core)
  await switching.vaults.listing.load()
  return switching
}

const getOpenedIds = ({ openVault }: Core) => openVault.mock.calls.map(([sent]) => sent.id)

const getRemovedIds = ({ removeVaultCopy }: Core) =>
  removeVaultCopy.mock.calls.map(([sent]) => sent.vaultId)

describe('the list of the vaults', () => {
  it('is empty and does not know of Numen Sync before it loads', () => {
    const { vaults } = switchVaults(scriptCore())

    expect(vaults.listing.vaults.value).toStrictEqual([])
    expect(vaults.listing.synced.value.away).toStrictEqual([])
    expect(vaults.listing.phoneIdentity.value).toBeNull()
    expect(vaults.isBusy.value).toBe(false)
  })

  it('offers the vaults of the phone with the open one marked, then the synced vaults not on the phone', async () => {
    const core = scriptCore()
    core.listRemoteVaults.mockReturnValue({ vaults: [BOOKS, SYNCED_GARDEN] })
    const { vaults } = await loadVaults(core)

    const sections = getVaultSections(
      vaults.listing.vaults.value,
      vaults.listing.synced.value.away,
      FIRST.id,
      'Vaults',
    )

    expect(sections.map((section) => section.title)).toStrictEqual(['Vaults'])
    expect(
      sections[0]?.choices.map(({ name, isCurrent, isAway }) => ({ name, isCurrent, isAway })),
    ).toStrictEqual([
      { name: 'numen', isCurrent: true, isAway: undefined },
      { name: 'Garden', isCurrent: false, isAway: undefined },
      { name: 'Books', isCurrent: undefined, isAway: true },
    ])
  })

  it('shares the pending local request with a second load', async () => {
    const core = scriptCore()
    core.getIdentity.mockReturnValue({})
    let release!: () => void
    const waiting = new Promise<void>((resolve) => {
      release = resolve
    })
    core.listVaults.mockImplementation(async () => {
      await waiting
      return { vaults: [FIRST] }
    })
    const { vaults } = switchVaults(core)

    const first = vaults.listing.load()
    const second = vaults.listing.load()
    expect(vaults.listing.isLoadingLocal.value).toBe(true)

    release()
    await Promise.all([first, second])
    expect(core.listVaults).toHaveBeenCalledTimes(1)
    expect(vaults.listing.vaults.value).toHaveLength(1)
    expect(vaults.listing.isLoadingLocal.value).toBe(false)
    expect(core.listRemoteVaults).not.toHaveBeenCalled()
  })

  it('knows whether the phone has an identity once it loads', async () => {
    const core = scriptCore()
    const linked = await loadVaults(core)
    core.getIdentity.mockReturnValue({})
    const without = await loadVaults(core)

    expect(without.vaults.listing.phoneIdentity.value).toBeUndefined()
    expect(linked.vaults.listing.phoneIdentity.value).toMatchObject({
      accountFingerprint: IDENTITY.accountFingerprint,
    })
  })

  it('does not know of Numen Sync while the identity is not read', async () => {
    const core = scriptCore()
    core.getIdentity.mockImplementation(failWithClosedIndex)

    const { vaults } = await loadVaults(core)

    expect(vaults.listing.phoneIdentity.value).toBeNull()
  })

  it('has no vault and shows why when the vaults are not listed, then forgets it on the next load', async () => {
    const core = scriptCore()
    core.listVaults.mockImplementationOnce(failWithClosedIndex)
    const { vaults } = await loadVaults(core)

    expect(vaults.listing.vaults.value).toStrictEqual([])
    expect(vaults.listing.localProblem.value).toBe('not possible right now')

    await vaults.listing.load()

    expect(vaults.listing.vaults.value).toHaveLength(2)
    expect(vaults.listing.localProblem.value).toBe('')
  })

  it('keeps both kinds of vaults and shows why when a Sync refresh fails', async () => {
    const core = scriptCore()
    core.listRemoteVaults.mockReturnValueOnce({ vaults: [BOOKS] })
    const { vaults } = await loadVaults(core)

    core.listRemoteVaults.mockImplementation(dropListing)
    await vaults.listing.load()

    expect(vaults.listing.synced.value.away).toHaveLength(1)
    expect(vaults.listing.syncProblem.value).toBe('The cloud vaults could not be listed')
    expect(vaults.listing.vaults.value).toHaveLength(2)
  })

  it('keeps the cloud list when switching local vaults and the new sheet loses its request', async () => {
    const core = scriptCore()
    const clients = createScriptedVaultClients(core)
    const api = createVaultApi(clients, '/data')
    const identity = createIdentityApi(clients.identity)
    const first = useVaultSwitch(api, identity, () => undefined)
    core.listRemoteVaults.mockReturnValueOnce({ vaults: [BOOKS, SYNCED_GARDEN] })
    await first.listing.load()
    core.getVaultState.mockReturnValue(GARDEN)
    await first.choose(GARDEN.id)

    const second = useVaultSwitch(api, identity, () => undefined)
    core.listRemoteVaults.mockImplementationOnce(dropListing)
    await second.listing.load()
    expect(second.listing.synced.value.away).toStrictEqual([
      { remoteId: BOOKS.remoteId, name: BOOKS.name },
    ])
    expect(second.listing.synced.value.syncingIds).toStrictEqual([GARDEN.id])
    await second.listing.load()
    expect(second.listing.synced.value.away).toStrictEqual([])
  })

  it('drops the old cloud list when another account cannot list its vaults', async () => {
    const core = scriptCore()
    core.listRemoteVaults.mockReturnValueOnce({ vaults: [BOOKS] })
    const { vaults } = await loadVaults(core)
    core.getIdentity.mockReturnValue({
      identity: createWireIdentity({ accountFingerprint: 'other' }),
    })
    core.listRemoteVaults.mockImplementation(dropListing)

    await vaults.listing.load()
    expect(vaults.listing.synced.value.away).toStrictEqual([])
  })

  it('clears the previous account on an explicit refusal', async () => {
    const core = scriptCore()
    core.listRemoteVaults.mockReturnValueOnce({ vaults: [BOOKS] })
    const { vaults } = await loadVaults(core)
    core.listRemoteVaults.mockImplementationOnce(() => {
      throw new ConnectError('error.deviceRemoved', Code.FailedPrecondition)
    })
    await vaults.listing.load()
    expect(vaults.listing.synced.value.away).toStrictEqual([])
    core.listRemoteVaults.mockImplementationOnce(dropListing)
    await vaults.listing.load()
    expect(vaults.listing.synced.value.away).toStrictEqual([])
  })

  it('ignores a reply from a server that changed during the refresh', async () => {
    const core = scriptCore()
    const clients = createScriptedVaultClients(core)
    let server = 'a'
    const api = createVaultApi(clients, '/data', () => server)
    const identity = createIdentityApi(clients.identity)
    const { listing } = useVaultSwitch(api, identity, () => undefined)
    core.listRemoteVaults.mockReturnValueOnce({ vaults: [BOOKS] })
    await listing.load()
    core.listRemoteVaults.mockImplementationOnce(() => {
      server = 'b'
      return { vaults: [BOOKS] }
    })
    await listing.load()
    expect(listing.synced.value.away).toStrictEqual([])
  })
})

describe('a vault that is chosen or made', () => {
  it('is opened and passed to the caller as the core shows it', async () => {
    const core = scriptCore()
    const { vaults, opened } = await loadVaults(core)
    core.getVaultState.mockReturnValue(GARDEN)

    await vaults.choose(GARDEN.id)

    expect(getOpenedIds(core)).toStrictEqual([GARDEN.id])
    expect(opened).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
    expect(vaults.isBusy.value).toBe(false)
  })

  it('is made of the synced vault chosen in the sheet, connected to it and opened', async () => {
    const core = scriptCore()
    const path = `${VAULTS_FOLDER}/Books`
    core.listRemoteVaults.mockReturnValue({ vaults: [BOOKS] })
    core.suggestVaultPath.mockReturnValue({ folder: VAULTS_FOLDER, path })
    core.getVaultState.mockReturnValue({ id: NEW_VAULT.id, name: 'Books', path })
    const { vaults, opened } = await loadVaults(core)
    const [list] = getVaultSections(
      vaults.listing.vaults.value,
      vaults.listing.synced.value.away,
      FIRST.id,
      'Vaults',
    )

    await vaults.choose(list?.choices.find((choice) => choice.isAway)?.id ?? '')

    expect(
      core.openRemoteVault.mock.calls.map(([sent]) => ({
        remoteId: sent.remoteId,
        path: sent.path,
      })),
    ).toStrictEqual([{ remoteId: BOOKS.remoteId, path }])
    expect(getOpenedIds(core)).toStrictEqual([NEW_VAULT.id])
    expect(opened).toStrictEqual([{ id: NEW_VAULT.id, name: 'Books' }])
    core.listRemoteVaults.mockImplementationOnce(dropListing)
    await vaults.listing.load()
    expect(vaults.listing.synced.value.away).toStrictEqual([])
    expect(vaults.listing.synced.value.syncingIds).toStrictEqual([NEW_VAULT.id])
  })

  it('leaves the open vault and says why when the core does not open it', async () => {
    const core = scriptCore()
    core.openVault.mockImplementation(failWithClosedIndex)
    const { vaults, opened, failures } = await loadVaults(core)

    await vaults.choose(GARDEN.id)

    expect(failures).toStrictEqual([
      { title: 'Vault “Garden” not opened', reason: 'Not possible right now' },
    ])
    expect(opened).toStrictEqual([])
    expect(vaults.isBusy.value).toBe(false)
  })

  it('is named when it is a synced vault that is not made on the phone', async () => {
    const core = scriptCore()
    core.listRemoteVaults.mockReturnValue({ vaults: [BOOKS] })
    core.openRemoteVault.mockImplementation(failWithClosedIndex)
    const { vaults, failures } = await loadVaults(core)

    await vaults.choose(`synced:${BOOKS.remoteId}`)

    expect(failures).toStrictEqual([
      { title: 'Vault “Books” not opened', reason: 'Not possible right now' },
    ])
  })

  it('is opened one at a time', async () => {
    const core = scriptCore()
    const { vaults, opened } = await loadVaults(core)

    const first = vaults.choose(GARDEN.id)
    expect(vaults.isBusy.value).toBe(true)
    await vaults.choose(FIRST.id)
    await first

    expect(getOpenedIds(core)).toStrictEqual([GARDEN.id])
    expect(opened).toHaveLength(1)
    expect(vaults.isBusy.value).toBe(false)
  })
})

describe('a vault that is removed from the phone', () => {
  it('is removed after another vault is opened when it is the open one, and is offered as not on the phone', async () => {
    const core = scriptCore()
    core.listRemoteVaults.mockReturnValueOnce({ vaults: [SYNCED_GARDEN] })
    const { vaults, opened } = await loadVaults(core)
    expect(vaults.listing.synced.value.syncingIds).toStrictEqual([GARDEN.id])
    core.listVaults.mockReturnValue({ vaults: [FIRST] })
    core.listRemoteVaults.mockReturnValue({ vaults: [{ ...SYNCED_GARDEN, vaultId: '' }] })

    expect(await vaults.removeFromPhone(GARDEN.id, GARDEN.id, true)).toMatchObject({ ok: true })

    expect(getOpenedIds(core)).toStrictEqual([FIRST.id])
    expect(getRemovedIds(core)).toStrictEqual([GARDEN.id])
    expect(core.openVault).toHaveBeenCalledBefore(core.removeVaultCopy)
    expect(opened).toStrictEqual([{ id: FIRST.id, name: 'numen' }])
    expect(vaults.listing.vaults.value).toStrictEqual([{ id: FIRST.id, name: 'numen' }])
    expect(vaults.listing.synced.value).toStrictEqual({
      away: [{ remoteId: 'remote-Garden', name: 'Garden' }],
      syncingIds: [],
    })
  })

  it('is opened again with an error when it was the open one and the core refuses to remove it', async () => {
    const core = scriptCore()
    core.removeVaultCopy.mockReturnValue({
      error: WIRE_ERROR_CODE.UNAVAILABLE,
      detail: 'error.notConnected',
    })
    const { vaults, opened } = await loadVaults(core)

    const removed = await vaults.removeFromPhone(GARDEN.id, GARDEN.id, true)

    expect(removed).toStrictEqual(asFailure(NOT_CONNECTED))
    expect(getOpenedIds(core)).toStrictEqual([FIRST.id, GARDEN.id])
    expect(opened).toStrictEqual([])
    expect(vaults.listing.vaults.value).toHaveLength(2)
  })

  it('is not removed when it is the only one and the core refuses', async () => {
    const core = scriptCore()
    const detail = 'Garden is the vault the window shows'
    core.listVaults.mockReturnValue({ vaults: [GARDEN] })
    core.removeVaultCopy.mockReturnValue({ error: WIRE_ERROR_CODE.VAULT_CURRENT, detail })
    const { vaults } = await loadVaults(core)

    const removed = await vaults.removeFromPhone(GARDEN.id, GARDEN.id, true)

    expect(getRemovedIds(core)).toStrictEqual([GARDEN.id])
    expect(removed).toStrictEqual(asFailure('vault is currently open'))
    expect(core.openVault).not.toHaveBeenCalled()
    expect(vaults.listing.vaults.value).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
  })

  it('stays, with no vault opened, when it is not the open one and the core refuses', async () => {
    const core = scriptCore()
    core.removeVaultCopy.mockReturnValue({
      error: WIRE_ERROR_CODE.UNAVAILABLE,
      detail: 'error.notConnected',
    })
    const { vaults } = await loadVaults(core)

    const removed = await vaults.removeFromPhone(GARDEN.id, FIRST.id, true)

    expect(removed).toStrictEqual(asFailure(NOT_CONNECTED))
    expect(core.openVault).not.toHaveBeenCalled()
    expect(vaults.listing.vaults.value).toHaveLength(2)
    expect(vaults.isBusy.value).toBe(false)
  })
})
