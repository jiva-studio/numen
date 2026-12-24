/**
 * The vaults of the phone over the vault, vaults and remote vault services of the core. The core behind `fetch` is a
 * stand-in that keeps the list of vaults; a call it fails answers with an error of the Connect protocol.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createBearerTransport } from '@numen/core-client'
import { createMobileClients } from '@/shared/api/clients'
import { VAULTS_FOLDER, createVaultsCore, stubVaultsFetch, type VaultsCore } from '@/shared/testing/vaultsCore'
import { readOpenVault } from '../model/readOpenVault'
import { createVaultApi } from './vaults'

const FIRST = { id: 'vault-1', name: 'numen', path: '/data/vault' }
const GARDEN = { id: 'vault-2', name: 'Garden', path: `${VAULTS_FOLDER}/Garden` }

interface Answers {
  readonly failing?: readonly string[]
  readonly replies?: Readonly<Record<string, object>>
}

function createVaults(core: VaultsCore, answers: Answers = {}, dir = '/data') {
  const answerCore = stubVaultsFetch(core)
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const method = String(input instanceof Request ? input.url : input)
      .split('/')
      .pop()
    if (method !== undefined && answers.failing?.includes(method)) {
      return new Response(JSON.stringify({ code: 'failed_precondition', message: 'the vault index is closed' }), {
        status: 400,
        headers: { 'content-type': 'application/json' },
      })
    }
    const reply = method === undefined ? undefined : answers.replies?.[method]
    if (reply !== undefined) {
      return new Response(JSON.stringify(reply), { headers: { 'content-type': 'application/json' } })
    }
    return answerCore(input, init)
  })
  return createVaultApi(createMobileClients(createBearerTransport('http://127.0.0.1:1', 't0ken')), dir)
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('createVaultApi', () => {
  it('reads the vault the core shows', async () => {
    const vaults = createVaults(createVaultsCore([FIRST, GARDEN]))

    expect(await vaults.getOpenVault()).toStrictEqual({ ok: true, value: { id: 'vault-1', name: 'numen' } })
    expect(await readOpenVault(vaults)).toStrictEqual({ id: 'vault-1', name: 'numen' })
  })

  it('stops the start with the text of the failure when the core cannot tell the vault it shows', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), { failing: ['GetVaultState'] })

    const shown = await vaults.getOpenVault()

    expect(shown.ok).toBe(false)
    await expect(readOpenVault(vaults)).rejects.toThrow(shown.ok ? '' : shown.error)
    expect(shown.ok ? '' : shown.error).toContain('the vault index is closed')
  })

  it('lists the vaults of the phone by id and name', async () => {
    const vaults = createVaults(createVaultsCore([FIRST, GARDEN]))

    expect(await vaults.listVaults()).toStrictEqual({
      ok: true,
      value: [
        { id: 'vault-1', name: 'numen' },
        { id: 'vault-2', name: 'Garden' },
      ],
    })
  })

  it('lists the synced vaults that are not on the phone and the vaults of the phone that sync', async () => {
    const vaults = createVaults(
      createVaultsCore(
        [FIRST, GARDEN],
        [
          { remoteId: 'remote-Books', name: 'Books', vaultId: '' },
          { remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id },
        ],
      ),
    )

    expect(await vaults.listSyncedVaults()).toStrictEqual({
      ok: true,
      value: { away: [{ remoteId: 'remote-Books', name: 'Books' }], syncingIds: [GARDEN.id] },
    })
  })

  it('removes a vault of the phone that syncs and gives the reason a removal is refused', async () => {
    const core = createVaultsCore([FIRST, GARDEN], [{ remoteId: 'remote-Garden', name: 'Garden', vaultId: GARDEN.id }])
    const vaults = createVaults(core)

    expect(await vaults.removeVaultCopy(FIRST.id)).toStrictEqual({ ok: false, error: 'the vault is open' })
    expect(await vaults.removeVaultCopy(GARDEN.id)).toStrictEqual({ ok: true, value: undefined })
    expect(await vaults.listVaults()).toStrictEqual({ ok: true, value: [{ id: 'vault-1', name: 'numen' }] })
    expect(await vaults.listSyncedVaults()).toStrictEqual({
      ok: true,
      value: { away: [{ remoteId: 'remote-Garden', name: 'Garden' }], syncingIds: [] },
    })
  })

  it('gives the text of the failure when the synced vaults are not listed', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), { failing: ['ListRemoteVaults'] })

    const listed = await vaults.listSyncedVaults()

    expect(listed.ok ? '' : listed.error).toContain('the vault index is closed')
  })

  it('opens the vault by its id', async () => {
    const core = createVaultsCore([FIRST, GARDEN])
    const vaults = createVaults(core)

    expect(await vaults.openVault('vault-2')).toStrictEqual({ ok: true, value: undefined })
    expect(core.getOpenId()).toBe('vault-2')
  })

  it('gives the reason the core did not open the vault, its detail first', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), {
      replies: { OpenVault: { error: 'ERROR_CODE_INVALID', detail: 'the folder is not a vault' } },
    })

    expect(await vaults.openVault('vault-1')).toStrictEqual({ ok: false, error: 'the folder is not a vault' })
  })

  it('says that the folder of a vault cannot be read', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), {
      replies: { OpenVault: { error: 'ERROR_CODE_UNREADABLE' } },
    })

    expect(await vaults.openVault('vault-1')).toStrictEqual({
      ok: false,
      error: 'the folder cannot be read',
    })
  })

  it('gives the sentence of the error code when the core gives no detail of an open', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]))

    const opened = await vaults.openVault('vault-9')

    expect(opened.ok).toBe(false)
    expect(opened.ok ? '' : opened.error).not.toBe('')
  })

  it('gives the text of the failure when the open call fails', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), { failing: ['OpenVault'] })

    const opened = await vaults.openVault('vault-1')

    expect(opened.ok ? '' : opened.error).toContain('the vault index is closed')
  })

  it('makes a vault in the vaults folder of the core, whatever slashes end the folder of the core', async () => {
    const core = createVaultsCore([FIRST])
    const vaults = createVaults(core, {}, '/data//')

    expect(await vaults.createVault('Recipes')).toStrictEqual({ ok: true, value: 'vault-2' })
    expect(core.calls.map((call) => call.body)).toStrictEqual([
      { name: 'Recipes', folder: VAULTS_FOLDER },
      { path: `${VAULTS_FOLDER}/Recipes`, name: 'Recipes' },
    ])
  })

  it('makes no vault when the core suggests no folder', async () => {
    const core = createVaultsCore([FIRST])
    const vaults = createVaults(core, { failing: ['SuggestVaultPath'] })

    const made = await vaults.createVault('Recipes')

    expect(made.ok ? '' : made.error).toContain('the vault index is closed')
    expect(core.calls.map((call) => call.method)).not.toContain('AddVault')
  })

  it('gives the text of the failure when the add call fails', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), { failing: ['AddVault'] })

    const made = await vaults.createVault('Recipes')

    expect(made.ok ? '' : made.error).toContain('the vault index is closed')
  })

  it('gives the reason the core did not add the vault, its detail first', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), {
      replies: { AddVault: { error: 'ERROR_CODE_ALREADY_EXISTS', detail: 'a vault is in the folder already' } },
    })

    expect(await vaults.createVault('Recipes')).toStrictEqual({ ok: false, error: 'a vault is in the folder already' })
  })

  it('fails when the core adds no vault, even with no error', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), { replies: { AddVault: {} } })

    const made = await vaults.createVault('Recipes')

    expect(made.ok).toBe(false)
    expect(made.ok ? '' : made.error).not.toBe('')
  })

  it('fails with the error of the core even when it names the vault it added', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]), {
      replies: { AddVault: { vault: GARDEN, error: 'ERROR_CODE_INVALID', detail: 'the name is not a folder name' } },
    })

    expect(await vaults.createVault('Recipes')).toStrictEqual({ ok: false, error: 'the name is not a folder name' })
  })

  it('makes a vault of a synced vault in the vaults folder and gives its id', async () => {
    const core = createVaultsCore([FIRST], [{ remoteId: 'remote-Books', name: 'Books', vaultId: '' }])
    const vaults = createVaults(core)

    expect(await vaults.createSyncedVault({ remoteId: 'remote-Books', name: 'Books' })).toStrictEqual({
      ok: true,
      value: 'vault-2',
    })
    expect(core.calls.at(-1)?.body).toStrictEqual({ remoteId: 'remote-Books', path: `${VAULTS_FOLDER}/Books` })
  })

  it('makes no synced vault when the core suggests no folder', async () => {
    const core = createVaultsCore([FIRST], [{ remoteId: 'remote-Books', name: 'Books', vaultId: '' }])
    const vaults = createVaults(core, { failing: ['SuggestVaultPath'] })

    const made = await vaults.createSyncedVault({ remoteId: 'remote-Books', name: 'Books' })

    expect(made.ok ? '' : made.error).toContain('the vault index is closed')
    expect(core.calls.map((call) => call.method)).not.toContain('OpenRemoteVault')
  })

  it('gives the reason the core did not connect the synced vault', async () => {
    const vaults = createVaults(createVaultsCore([FIRST]))

    expect(await vaults.createSyncedVault({ remoteId: 'remote-Gone', name: 'Gone' })).toStrictEqual({
      ok: false,
      error: 'no such synced vault',
    })
  })
})
