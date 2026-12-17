/**
 * The vaults of the phone: listing them, opening one, making a new one and making one of a synced vault. The switch
 * runs over the real vault and identity calls; the core behind `fetch` is a stand-in that keeps the list of vaults,
 * and a call it fails answers with an error of the Connect protocol.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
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
  options: { failing?: readonly string[]; isLinked?: boolean } = {},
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
  const vaults = useVaultSwitch(
    createVaultApi(clients, '/data'),
    createIdentityApi(clients.identity),
    (vault) => opened.push(vault),
  )
  return { vaults, opened, failingNow }
}

async function loadVaults(core: VaultsCore, options: { isLinked?: boolean } = {}) {
  const switching = switchVaults(core, options)
  await switching.vaults.load()
  return switching
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useVaultSwitch', () => {
  it('lists nothing, shows no problem and does not know of Numen Sync before it loads', () => {
    const { vaults } = switchVaults(createVaultsCore([FIRST]))

    expect(vaults.vaults.value).toStrictEqual([])
    expect(vaults.synced.value).toStrictEqual([])
    expect(vaults.problem.value).toBe('')
    expect(vaults.isLinked.value).toBeNull()
    expect(vaults.isBusy.value).toBe(false)
  })

  it('offers in one list the vaults of the phone with the open one marked, then the synced vaults not on the phone', async () => {
    const { vaults } = await loadVaults(
      createVaultsCore(
        [FIRST, GARDEN],
        [BOOKS, { remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id }],
      ),
    )

    const sections = getVaultSections(
      vaults.vaults.value,
      vaults.synced.value,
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

  it('knows whether the phone has an identity once it loads', async () => {
    const without = await loadVaults(createVaultsCore([FIRST]))
    const linked = await loadVaults(createVaultsCore([FIRST]), { isLinked: true })

    expect(without.vaults.isLinked.value).toBe(false)
    expect(linked.vaults.isLinked.value).toBe(true)
  })

  it('does not know of Numen Sync while the identity is not read', async () => {
    const { vaults } = switchVaults(createVaultsCore([FIRST]), { failing: ['GetIdentity'] })

    await vaults.load()

    expect(vaults.isLinked.value).toBeNull()
  })

  it('lists no vault and shows why when the vaults are not listed, then forgets it on the next load', async () => {
    const { vaults, failingNow } = switchVaults(createVaultsCore([FIRST, GARDEN]), {
      failing: ['ListVaults'],
    })
    await vaults.load()

    expect(vaults.vaults.value).toStrictEqual([])
    expect(vaults.problem.value).toContain('the vault index is closed')

    failingNow.clear()
    await vaults.load()

    expect(vaults.vaults.value).toHaveLength(2)
    expect(vaults.problem.value).toBe('')
  })

  it('offers no synced vault when Numen Sync does not list them', async () => {
    const { vaults, failingNow } = switchVaults(createVaultsCore([FIRST], [BOOKS]))
    await vaults.load()

    failingNow.add('ListRemoteVaults')
    await vaults.load()

    expect(vaults.synced.value).toStrictEqual([])
    expect(vaults.problem.value).toBe('')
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
    const { vaults, opened } = await loadVaults(core)
    const [list] = getVaultSections(
      vaults.vaults.value,
      vaults.synced.value,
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
    const { vaults, opened } = await loadVaults(core)

    await vaults.choose('vault-gone')

    expect(core.getOpenId()).toBe(FIRST.id)
    expect(vaults.problem.value).not.toBe('')
    expect(opened).toStrictEqual([])
    expect(vaults.isBusy.value).toBe(false)
  })

  it('forgets the problem of the last try when the next one starts', async () => {
    const { vaults, opened } = await loadVaults(createVaultsCore([FIRST, GARDEN]))
    await vaults.choose('vault-gone')

    const opening = vaults.choose(GARDEN.id)
    expect(vaults.problem.value).toBe('')
    await opening

    expect(opened).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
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
})
