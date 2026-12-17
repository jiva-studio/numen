/**
 * The vaults of the phone: opening one, making a new one and making one of a synced vault. The switch runs over the
 * real vault calls; the core behind `fetch` is a stand-in that keeps the list of vaults.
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

async function loadVaults(core: VaultsCore) {
  vi.stubGlobal('fetch', stubVaultsFetch(core))
  const clients = createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken'))
  const opened: Vault[] = []
  const vaults = useVaultSwitch(
    createVaultApi(clients, '/data'),
    createIdentityApi(clients.identity),
    (vault) => opened.push(vault),
  )
  await vaults.load()
  return { vaults, opened }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useVaultSwitch', () => {
  it('offers the vaults of the phone with the open one marked, then the synced vaults not on the phone', async () => {
    const { vaults } = await loadVaults(
      createVaultsCore(
        [FIRST, GARDEN],
        [
          { remoteId: 'remote-Books', name: 'Books', vaultId: '' },
          { remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id },
        ],
      ),
    )

    const sections = getVaultSections(vaults.vaults.value, vaults.synced.value, FIRST.id, WORDS)

    expect(sections.map((section) => section.title)).toStrictEqual([
      'On this phone',
      'In Numen Sync',
    ])
    expect(sections[0]?.choices.map(({ name, isCurrent }) => ({ name, isCurrent }))).toStrictEqual([
      { name: 'numen', isCurrent: true },
      { name: 'Garden', isCurrent: false },
    ])
    expect(sections[1]?.choices.map(({ name, isAway }) => ({ name, isAway }))).toStrictEqual([
      { name: 'Books', isAway: true },
    ])
  })

  it('offers no Numen Sync section while no synced vault waits', async () => {
    const { vaults } = await loadVaults(createVaultsCore([FIRST]))

    expect(
      getVaultSections(vaults.vaults.value, vaults.synced.value, FIRST.id, WORDS),
    ).toHaveLength(1)
  })

  it('opens the vault chosen', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { vaults, opened } = await loadVaults(core)

    await vaults.choose(GARDEN.id)

    expect(core.getOpenId()).toBe(GARDEN.id)
    expect(opened).toStrictEqual([{ id: GARDEN.id, name: 'Garden' }])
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
    const core = createVaultsCore(
      [FIRST],
      [{ remoteId: 'remote-Books', name: 'Books', vaultId: '' }],
    )
    const { vaults, opened } = await loadVaults(core)
    const [, synced] = getVaultSections(vaults.vaults.value, vaults.synced.value, FIRST.id, WORDS)

    await vaults.choose(synced?.choices[0]?.id ?? '')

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
    expect(vaults.isBusy.value).toBe(false)
  })
})
