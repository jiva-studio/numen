/**
 * Switching between the vaults of the phone over the real vault calls; the core behind `fetch` is a stand-in that
 * keeps the list of vaults, and a call it fails answers with an error of the Connect protocol.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createBearerTransport } from '@numen/core-client'
import { createVaultApi, type Vault } from '@/entities/vault'
import { createMobileClients } from '@/shared/api/clients'
import { VAULTS_FOLDER, createVaultsCore, stubVaultsFetch, type VaultsCore } from '@/shared/testing/vaultsCore'
import { useVaultSwitch } from './useVaultSwitch'

const FIRST = { id: 'vault-1', name: 'numen', path: '/data/vault' }
const GARDEN = { id: 'vault-2', name: 'Garden', path: `${VAULTS_FOLDER}/Garden` }
const BOOKS = { remoteId: 'remote-Books', name: 'Books', vaultId: '' }

function switchVaults(core: VaultsCore, failing: readonly string[] = []) {
  const answerCore = stubVaultsFetch(core)
  const failingNow = new Set(failing)
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const method = String(input instanceof Request ? input.url : input)
      .split('/')
      .pop()
    if (method !== undefined && failingNow.has(method)) {
      return new Response(JSON.stringify({ code: 'failed_precondition', message: 'the vault index is closed' }), {
        status: 400,
        headers: { 'content-type': 'application/json' },
      })
    }
    return answerCore(input, init)
  })
  const opened: Vault[] = []
  const vaults = createVaultApi(createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken')), '/data')
  const switching = useVaultSwitch(vaults, (vault) => opened.push(vault))
  return { switching, opened, failingNow }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useVaultSwitch', () => {
  it('lists nothing and shows no problem before it loads', () => {
    const { switching } = switchVaults(createVaultsCore([FIRST]))

    expect(switching.vaults.value).toStrictEqual([])
    expect(switching.synced.value).toStrictEqual([])
    expect(switching.problem.value).toBe('')
    expect(switching.isBusy.value).toBe(false)
  })

  it('lists the vaults of the phone and the synced vaults not on it', async () => {
    const { switching } = switchVaults(createVaultsCore([FIRST, GARDEN], [BOOKS]))

    await switching.load()

    expect(switching.vaults.value).toStrictEqual([
      { id: 'vault-1', name: 'numen' },
      { id: 'vault-2', name: 'Garden' },
    ])
    expect(switching.synced.value).toStrictEqual([{ remoteId: 'remote-Books', name: 'Books' }])
  })

  it('lists no vault and shows why when the vaults are not listed, then forgets it on the next load', async () => {
    const { switching, failingNow } = switchVaults(createVaultsCore([FIRST, GARDEN]), ['ListVaults'])
    await switching.load()
    await switching.load()

    expect(switching.vaults.value).toStrictEqual([])
    expect(switching.problem.value).toContain('the vault index is closed')

    failingNow.clear()
    await switching.load()

    expect(switching.vaults.value).toHaveLength(2)
    expect(switching.problem.value).toBe('')
  })

  it('offers no synced vault when Numen Sync does not list them', async () => {
    const { switching, failingNow } = switchVaults(createVaultsCore([FIRST], [BOOKS]))
    await switching.load()

    failingNow.add('ListRemoteVaults')
    await switching.load()

    expect(switching.synced.value).toStrictEqual([])
    expect(switching.problem.value).toBe('')
  })

  it('opens the vault tapped and passes the vault the core shows', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { switching, opened } = switchVaults(core)

    await switching.open('vault-2')

    expect(opened).toStrictEqual([{ id: 'vault-2', name: 'Garden' }])
    expect(switching.isBusy.value).toBe(false)
  })

  it('opens one vault at a time', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const { switching, opened } = switchVaults(core)

    const first = switching.open('vault-2')
    expect(switching.isBusy.value).toBe(true)
    await switching.open('vault-1')
    await first

    expect(opened).toStrictEqual([{ id: 'vault-2', name: 'Garden' }])
    expect(core.calls.filter((call) => call.method === 'OpenVault')).toHaveLength(1)
  })

  it('keeps the vault the phone shows and shows why when the vault does not open', async () => {
    const { switching, opened } = switchVaults(createVaultsCore([FIRST]))

    await switching.open('vault-9')

    expect(opened).toStrictEqual([])
    expect(switching.problem.value).not.toBe('')
    expect(switching.isBusy.value).toBe(false)
  })

  it('forgets the problem of the last try when the next one starts', async () => {
    const { switching, opened } = switchVaults(createVaultsCore([FIRST, GARDEN]))
    await switching.open('vault-9')

    const opening = switching.open('vault-2')
    expect(switching.problem.value).toBe('')
    await opening

    expect(opened).toStrictEqual([{ id: 'vault-2', name: 'Garden' }])
  })

  it('makes a vault named Vault and opens it', async () => {
    const core = createVaultsCore([FIRST])
    const { switching, opened } = switchVaults(core)

    await switching.create()

    expect(opened).toStrictEqual([{ id: 'vault-2', name: 'Vault' }])
  })

  it('makes a vault of a synced vault and opens it', async () => {
    const core = createVaultsCore([FIRST], [BOOKS])
    const { switching, opened } = switchVaults(core)

    await switching.openSynced({ remoteId: 'remote-Books', name: 'Books' })

    expect(opened).toStrictEqual([{ id: 'vault-2', name: 'Books' }])
  })
})
