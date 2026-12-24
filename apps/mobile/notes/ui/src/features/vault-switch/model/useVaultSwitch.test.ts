/**
 * The vaults of the phone: listing them, opening one, making a new one and making one of a synced vault. The switch
 * runs over the real vault and identity calls; the core behind `fetch` is a stand-in that keeps the list of vaults,
 * and a call it fails answers with an error of the Connect protocol.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { asFailure } from '@numen/result'
import { flushPromises } from '@vue/test-utils'
import { createBearerTransport } from '@numen/core-client'
import { createIdentityApi } from '@/entities/identity'
import { createVaultApi, type Vault } from '@/entities/vault'
import { createMobileClients } from '@/shared/api/clients'
import {
  VAULTS_FOLDER,
  createVaultsCore,
  stubVaultsFetch,
  type VaultsCore,
} from '@/shared/testing/vaultsCore'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { getVaultSections } from '../lib/sections'
import { WORDS } from '../words'
import { useVaultSwitch } from './useVaultSwitch'

const FIRST = { id: 'vault-1', name: 'numen', path: '/data/vault' }
const GARDEN = { id: 'vault-2', name: 'Garden', path: `${VAULTS_FOLDER}/Garden` }
const BOOKS = { remoteId: 'remote-Books', name: 'Books', vaultId: '' }
const IDENTITY = {
  accountFingerprint: '3F2A 91C0 0000 1111 2222 3333 4444 5555',
  deviceFingerprint: 'AAAA BBBB CCCC DDDD 0000 1111 2222 3333',
  deviceName: 'localhost',
  deviceAddedAt: '2026-12-15T10:00:00Z',
}

function switchVaults(
  core: VaultsCore,
  options: {
    failing?: readonly string[]
    isLinked?: boolean
    beforeList?: () => Promise<void>
  } = {},
) {
  const answerCore = stubVaultsFetch(core, (method) =>
    method === 'GetIdentity' && options.isLinked === true ? { identity: IDENTITY } : {},
  )
  const failingNow = new Set(options.failing ?? [])
  vi.stubGlobal(
    'fetch',
    async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
      const method = String(input instanceof Request ? input.url : input)
        .split('/')
        .pop()
      if (method === 'ListVaults') await options.beforeList?.()
      if (method !== undefined && failingNow.has(method)) {
        return new Response(
          JSON.stringify({ code: 'failed_precondition', message: 'the vault index is closed' }),
          { status: 400, headers: { 'content-type': 'application/json' } },
        )
      }
      return answerCore(input, init)
    },
  )
  const clients = createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken'))
  const opened: Vault[] = []
  const failures: ActionFailure[] = []
  const vaults = useVaultSwitch(
    createVaultApi(clients, '/data'),
    createIdentityApi(clients.identity),
    (vault) => opened.push(vault),
    (failure) => failures.push(failure),
  )
  return { vaults, opened, failures, failingNow }
}

async function loadVaults(core: VaultsCore, options: { isLinked?: boolean } = {}) {
  const switching = switchVaults(core, options)
  await switching.vaults.listing.load()
  return switching
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useVaultSwitch', () => {
  it('lists nothing and does not know of Numen Sync before it loads', () => {
    const { vaults } = switchVaults(createVaultsCore([FIRST]))

    expect(vaults.listing.vaults.value).toStrictEqual([])
    expect(vaults.listing.synced.value.away).toStrictEqual([])
    expect(vaults.listing.phoneIdentity.value).toBeNull()
    expect(vaults.isBusy.value).toBe(false)
  })

  it('offers in one list the vaults of the phone with the open one marked, then the synced vaults not on the phone', async () => {
    const { vaults } = await loadVaults(
      createVaultsCore(
        [FIRST, GARDEN],
        [BOOKS, { remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id }],
      ),
      { isLinked: true },
    )

    const sections = getVaultSections(
      vaults.listing.vaults.value,
      vaults.listing.synced.value.away,
      FIRST.id,
      WORDS.vaults,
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
    const core = createVaultsCore([FIRST])
    let release!: () => void
    const waiting = new Promise<void>((resolve) => {
      release = resolve
    })
    const { vaults } = switchVaults(core, { beforeList: () => waiting })

    const first = vaults.listing.load()
    const second = vaults.listing.load()
    expect(vaults.listing.isLoadingLocal.value).toBe(true)

    release()
    await Promise.all([first, second])
    expect(core.calls.filter((call) => call.method === 'ListVaults')).toHaveLength(1)
    expect(vaults.listing.vaults.value).toHaveLength(1)
    expect(vaults.listing.isLoadingLocal.value).toBe(false)
    expect(core.calls.some((call) => call.method === 'ListRemoteVaults')).toBe(false)
  })

  it('knows whether the phone has an identity once it loads', async () => {
    const without = await loadVaults(createVaultsCore([FIRST]))
    const linked = await loadVaults(createVaultsCore([FIRST]), { isLinked: true })

    expect(without.vaults.listing.phoneIdentity.value).toBeUndefined()
    expect(linked.vaults.listing.phoneIdentity.value).toMatchObject({
      accountFingerprint: IDENTITY.accountFingerprint,
    })
  })

  it('does not know of Numen Sync while the identity is not read', async () => {
    const { vaults } = switchVaults(createVaultsCore([FIRST]), { failing: ['GetIdentity'] })

    await vaults.listing.load()

    expect(vaults.listing.phoneIdentity.value).toBeNull()
  })

  it('lists no vault and shows why when the vaults are not listed, then forgets it on the next load', async () => {
    const { vaults, failingNow } = switchVaults(createVaultsCore([FIRST, GARDEN]), {
      failing: ['ListVaults'],
    })
    await vaults.listing.load()

    expect(vaults.listing.vaults.value).toStrictEqual([])
    expect(vaults.listing.localProblem.value).toContain('the vault index is closed')

    failingNow.clear()
    await vaults.listing.load()

    expect(vaults.listing.vaults.value).toHaveLength(2)
    expect(vaults.listing.localProblem.value).toBe('')
  })

  it('keeps both lists and shows why when a Sync refresh fails', async () => {
    const { vaults, failingNow } = switchVaults(createVaultsCore([FIRST], [BOOKS]), {
      isLinked: true,
    })
    await vaults.listing.load()

    failingNow.add('ListRemoteVaults')
    await vaults.listing.load()

    expect(vaults.listing.synced.value.away).toHaveLength(1)
    expect(vaults.listing.syncProblem.value).toContain('the vault index is closed')
    expect(vaults.listing.vaults.value).toHaveLength(1)
  })

  it('opens the vault chosen', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { vaults, opened } = await loadVaults(core)

    await vaults.choose(GARDEN.id)

    expect(core.getOpenId()).toBe(GARDEN.id)
    expect(opened).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
    expect(vaults.isBusy.value).toBe(false)
  })

  it('makes an empty vault in a new folder of the phone and opens it', async () => {
    const core = createVaultsCore([
      FIRST,
      { id: 'vault-2', name: 'Vault', path: `${VAULTS_FOLDER}/Vault` },
    ])
    const { vaults, opened } = await loadVaults(core)

    await vaults.create()

    expect(core.calls.find((call) => call.method === 'AddVault')?.body).toStrictEqual({
      path: `${VAULTS_FOLDER}/Vault 2`,
      name: 'Vault',
    })
    expect(core.getOpenId()).toBe('vault-3')
    expect(opened).toHaveLength(1)
  })

  it('makes a vault of a synced vault chosen in the sheet, connects it and opens it', async () => {
    const core = createVaultsCore([FIRST], [BOOKS])
    const { vaults, opened } = await loadVaults(core, { isLinked: true })
    const [list] = getVaultSections(
      vaults.listing.vaults.value,
      vaults.listing.synced.value.away,
      FIRST.id,
      WORDS.vaults,
    )

    await vaults.choose(list?.choices.find((choice) => choice.isAway)?.id ?? '')

    expect(core.calls.find((call) => call.method === 'OpenRemoteVault')?.body).toStrictEqual({
      remoteId: 'remote-Books',
      path: `${VAULTS_FOLDER}/Books`,
    })
    expect(opened).toStrictEqual([{ id: 'vault-2', name: 'Books' }])
  })

  it('keeps the open vault and says why when the core does not open the vault', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { vaults, opened, failures, failingNow } = await loadVaults(core)
    failingNow.add('OpenVault')

    await vaults.choose(GARDEN.id)

    expect(core.getOpenId()).toBe(FIRST.id)
    expect(failures).toStrictEqual([
      { title: 'Vault “Garden” not opened', reason: 'The vault index is closed' },
    ])
    expect(opened).toStrictEqual([])
    expect(vaults.isBusy.value).toBe(false)
  })

  it.each([
    ['AddVault', 'Vault not created'],
    ['OpenVault', 'Vault “Vault” not opened'],
  ])('says what did not work when %s fails for a new vault', async (method, title) => {
    const { vaults, opened, failures, failingNow } = await loadVaults(createVaultsCore([FIRST]))
    failingNow.add(method)

    await vaults.create()

    expect(failures).toStrictEqual([{ title, reason: 'The vault index is closed' }])
    expect(opened).toStrictEqual([])
  })

  it('names the synced vault that is not made on the phone', async () => {
    const { vaults, failures, failingNow } = await loadVaults(createVaultsCore([FIRST], [BOOKS]), {
      isLinked: true,
    })
    failingNow.add('OpenRemoteVault')

    await vaults.choose(`synced:${BOOKS.remoteId}`)

    expect(failures).toStrictEqual([
      { title: 'Vault “Books” not opened', reason: 'The vault index is closed' },
    ])
  })

  it('opens one vault at a time', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { vaults, opened } = await loadVaults(core)

    const first = vaults.choose(GARDEN.id)
    expect(vaults.isBusy.value).toBe(true)
    await vaults.choose(FIRST.id)
    await first
    await flushPromises()

    expect(opened).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
    expect(core.calls.filter((call) => call.method === 'OpenVault')).toHaveLength(1)
    expect(vaults.isBusy.value).toBe(false)
  })

  it('removes the open vault that syncs from the phone, opens another and offers it as not on the phone', async () => {
    const core = createVaultsCore([FIRST, GARDEN], [{ remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id }])
    const { vaults, opened } = await loadVaults(core, { isLinked: true })
    await vaults.choose(GARDEN.id)
    expect(vaults.listing.synced.value.syncingIds).toStrictEqual([GARDEN.id])

    expect(await vaults.removeFromPhone(GARDEN.id, GARDEN.id)).toMatchObject({ ok: true })

    expect(core.getOpenId()).toBe(FIRST.id)
    expect(opened.at(-1)).toStrictEqual({ id: FIRST.id, name: 'numen' })
    expect(vaults.listing.vaults.value).toStrictEqual([{ id: FIRST.id, name: 'numen' }])
    expect(vaults.listing.synced.value.away).toStrictEqual([{ remoteId: 'remote-Garden', name: 'Garden' }])
    expect(vaults.listing.synced.value.syncingIds).toStrictEqual([])
  })

  it('keeps the open vault open when its removal is refused and says why', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { vaults, opened } = await loadVaults(core, { isLinked: true })
    await vaults.choose(GARDEN.id)

    const removed = await vaults.removeFromPhone(GARDEN.id, GARDEN.id)

    expect(removed).toStrictEqual(asFailure('the vault is not connected to a synced vault'))
    expect(core.getOpenId()).toBe(GARDEN.id)
    expect(opened).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
    expect(vaults.listing.vaults.value).toHaveLength(2)
  })

  it('leaves the only vault of the phone to the core, which fails it, and says why', async () => {
    const core = createVaultsCore([GARDEN], [{ remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id }])
    const { vaults } = await loadVaults(core, { isLinked: true })
    await vaults.choose(GARDEN.id)

    const removed = await vaults.removeFromPhone(GARDEN.id, GARDEN.id)

    expect(core.calls.filter((call) => call.method === 'RemoveVaultCopy')).toHaveLength(1)
    expect(removed).toMatchObject({ ok: false })
    expect(core.getOpenId()).toBe(GARDEN.id)
    expect(vaults.listing.vaults.value).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
  })

  it('keeps a vault that does not sync and says why', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { vaults } = await loadVaults(core, { isLinked: true })

    const removed = await vaults.removeFromPhone(GARDEN.id, FIRST.id)

    expect(removed).toStrictEqual(asFailure('the vault is not connected to a synced vault'))
    expect(core.getOpenId()).toBe(FIRST.id)
    expect(vaults.listing.vaults.value).toHaveLength(2)
    expect(vaults.isBusy.value).toBe(false)
  })
})
