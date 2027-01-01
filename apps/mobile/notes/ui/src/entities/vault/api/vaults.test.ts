/**
 * What the vault calls of the phone send to the vault, vaults and remote vault services of the core, and what they make
 * of its answers.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import {
  BOOKS,
  FIRST,
  GARDEN,
  SYNCED_GARDEN,
  VAULTS_FOLDER,
  createScriptedVaultClients,
  failWithClosedIndex,
  type VaultAnswer,
  type VaultAnswers,
} from '@/shared/testing/vaultsWire'
import { readOpenVault } from '../model/readOpenVault'
import { createVaultApi } from './vaults'

const RECIPES = { id: 'vault-3', name: 'Recipes', path: `${VAULTS_FOLDER}/Recipes` }

const createVaults = (answers: VaultAnswers, dir = '/data') =>
  createVaultApi(createScriptedVaultClients(answers), dir)

const suggest = (path: string) =>
  vi.fn<VaultAnswer<'suggestVaultPath'>>(() => ({ folder: VAULTS_FOLDER, path }))

afterEach(() => setPluginLocales([], createTranslator))

describe('createVaultApi', () => {
  it('reads the vault the core shows', async () => {
    const vaults = createVaults({ getVaultState: () => FIRST })

    expect(await vaults.getOpenVault()).toStrictEqual({
      ok: true,
      value: { id: 'vault-1', name: 'numen' },
    })
    expect(await readOpenVault(vaults)).toStrictEqual({ id: 'vault-1', name: 'numen' })
  })

  it('stops the start with the text of the failure when the core cannot tell the vault it shows', async () => {
    const vaults = createVaults({ getVaultState: failWithClosedIndex })

    const shown = await vaults.getOpenVault()

    expect(shown.ok).toBe(false)
    await expect(readOpenVault(vaults)).rejects.toThrow(shown.ok ? '' : shown.error)
    expect(shown.ok ? '' : shown.error).toBe('not possible right now')
  })

  it('lists the vaults of the phone by id and name', async () => {
    const vaults = createVaults({ listVaults: () => ({ vaults: [FIRST, GARDEN] }) })

    expect(await vaults.listVaults()).toStrictEqual({
      ok: true,
      value: [
        { id: 'vault-1', name: 'numen' },
        { id: 'vault-2', name: 'Garden' },
      ],
    })
  })

  it('lists the synced vaults that are not on the phone and the vaults of the phone that sync', async () => {
    const vaults = createVaults({ listRemoteVaults: () => ({ vaults: [BOOKS, SYNCED_GARDEN] }) })

    expect(await vaults.synced.list('account')).toStrictEqual({
      ok: true,
      value: { away: [{ remoteId: 'remote-Books', name: 'Books' }], syncingIds: [GARDEN.id] },
    })
  })

  it('gives the text of the failure when the synced vaults are not listed', async () => {
    const vaults = createVaults({ listRemoteVaults: failWithClosedIndex })

    const listed = await vaults.synced.list('account')

    expect(listed.ok ? '' : listed.error).toBe('not possible right now')
  })

  it('removes the vault of the id from the phone', async () => {
    const removeVaultCopy = vi.fn<VaultAnswer<'removeVaultCopy'>>(() => ({}))

    expect(await createVaults({ removeVaultCopy }).removeVault(GARDEN.id, true)).toStrictEqual({
      ok: true,
      value: undefined,
    })
    expect(removeVaultCopy.mock.calls.map(([sent]) => sent.vaultId)).toStrictEqual([GARDEN.id])
  })

  it('gives the reason a removal is refused', async () => {
    const vaults = createVaults({
      removeVaultCopy: () => ({
        error: WIRE_ERROR_CODE.VAULT_CURRENT,
        detail: 'numen is the vault the window shows',
      }),
    })

    expect(await vaults.removeVault(FIRST.id, true)).toStrictEqual({
      ok: false,
      error: 'vault is currently open',
    })
  })
})

describe('createVaultApi opening a vault', () => {
  it('opens the vault by its id', async () => {
    const openVault = vi.fn<VaultAnswer<'openVault'>>(() => ({}))

    expect(await createVaults({ openVault }).openVault('vault-2')).toStrictEqual({
      ok: true,
      value: undefined,
    })
    expect(openVault.mock.calls.map(([sent]) => sent.id)).toStrictEqual(['vault-2'])
  })

  it.each([
    [
      'that the folder cannot be a vault, and not the detail of the core',
      { error: WIRE_ERROR_CODE.INVALID, detail: 'the folder is not a vault' },
      'the folder cannot be a vault',
    ],
    [
      'that the folder cannot be read',
      { error: WIRE_ERROR_CODE.UNREADABLE },
      'the folder cannot be read',
    ],
    [
      'that the vault is not on the phone',
      { error: WIRE_ERROR_CODE.NOT_FOUND },
      'it is not on this phone',
    ],
  ])('says why the core did not open the vault: %s', async (_reason, answer, error) => {
    const vaults = createVaults({ openVault: () => answer })

    expect(await vaults.openVault('vault-1')).toStrictEqual({ ok: false, error })
  })

  it('gives the text of the failure when the open call fails', async () => {
    const opened = await createVaults({ openVault: failWithClosedIndex }).openVault('vault-1')

    expect(opened.ok ? '' : opened.error).toBe('not possible right now')
  })
})

describe('createVaultApi making a vault', () => {
  it('makes a vault at the path the core suggests in the vaults folder, whatever slashes end the folder of the core', async () => {
    const suggestVaultPath = suggest(`${VAULTS_FOLDER}/Recipes 2`)
    const addVault = vi.fn<VaultAnswer<'addVault'>>(() => ({ vault: RECIPES }))
    const vaults = createVaults({ suggestVaultPath, addVault }, '/data//')

    expect(await vaults.createVault('Recipes')).toStrictEqual({ ok: true, value: 'vault-3' })

    expect(
      suggestVaultPath.mock.calls.map(([{ name, folder }]) => ({ name, folder })),
    ).toStrictEqual([{ name: 'Recipes', folder: VAULTS_FOLDER }])
    expect(addVault.mock.calls.map(([{ path, name }]) => ({ path, name }))).toStrictEqual([
      { path: `${VAULTS_FOLDER}/Recipes 2`, name: 'Recipes' },
    ])
  })

  it('makes no vault when the core suggests no folder', async () => {
    const addVault = vi.fn<VaultAnswer<'addVault'>>(() => ({ vault: RECIPES }))

    const made = await createVaults({
      suggestVaultPath: failWithClosedIndex,
      addVault,
    }).createVault('Recipes')

    expect(made.ok ? '' : made.error).toBe('not possible right now')
    expect(addVault).not.toHaveBeenCalled()
  })

  it('gives the text of the failure when the add call fails', async () => {
    const made = await createVaults({
      suggestVaultPath: suggest(RECIPES.path),
      addVault: failWithClosedIndex,
    }).createVault('Recipes')

    expect(made.ok ? '' : made.error).toBe('not possible right now')
  })

  it.each([
    [
      'by its code and not by its detail',
      { error: WIRE_ERROR_CODE.VAULT_OVERLAPS, detail: 'a vault is in the folder already' },
      'folder overlaps an existing vault',
    ],
    [
      'even when it names the vault it added',
      {
        vault: GARDEN,
        error: WIRE_ERROR_CODE.INVALID,
        detail: 'the name is not a folder name',
      },
      'the folder cannot be a vault',
    ],
  ])('gives the reason the core did not add the vault, %s', async (_case, answer, error) => {
    const vaults = createVaults({
      suggestVaultPath: suggest(RECIPES.path),
      addVault: () => answer,
    })

    expect(await vaults.createVault('Recipes')).toStrictEqual({ ok: false, error })
  })

  it('fails when the core adds no vault, even with no error', async () => {
    const made = await createVaults({
      suggestVaultPath: suggest(RECIPES.path),
      addVault: () => ({}),
    }).createVault('Recipes')

    expect(made.ok).toBe(false)
    expect(made.ok ? '' : made.error).not.toBe('')
  })
})

describe('createVaultApi making a vault of a synced vault', () => {
  const PATH = `${VAULTS_FOLDER}/Books`

  it('makes the vault at the path the core suggests and gives its id', async () => {
    const openRemoteVault = vi.fn<VaultAnswer<'openRemoteVault'>>(() => ({ vaultId: 'vault-2' }))
    const vaults = createVaults({ suggestVaultPath: suggest(PATH), openRemoteVault })

    expect(await vaults.createSyncedVault(BOOKS)).toStrictEqual({ ok: true, value: 'vault-2' })
    expect(
      openRemoteVault.mock.calls.map(([{ remoteId, path }]) => ({ remoteId, path })),
    ).toStrictEqual([{ remoteId: 'remote-Books', path: PATH }])
  })

  it('makes no vault when the core suggests no folder', async () => {
    const openRemoteVault = vi.fn<VaultAnswer<'openRemoteVault'>>(() => ({ vaultId: 'vault-2' }))

    const made = await createVaults({
      suggestVaultPath: failWithClosedIndex,
      openRemoteVault,
    }).createSyncedVault(BOOKS)

    expect(made.ok ? '' : made.error).toBe('not possible right now')
    expect(openRemoteVault).not.toHaveBeenCalled()
  })

  it('gives the reason the core did not connect the synced vault', async () => {
    const vaults = createVaults({
      suggestVaultPath: suggest(PATH),
      openRemoteVault: () => ({
        error: WIRE_ERROR_CODE.INVALID,
        detail: '/data/vaults/Books is not empty',
      }),
    })

    expect(await vaults.createSyncedVault(BOOKS)).toStrictEqual({
      ok: false,
      error: 'the folder cannot be a vault',
    })
  })

  it('gives the reason of the provider that refuses to connect the synced vault', async () => {
    setPluginLocales(
      [
        {
          id: 'org.example.cloud',
          capabilities: ['vault.provider'],
          locales: { en: '{"error.folderMissing":"The folder of {name} is missing"}' },
        },
      ],
      createTranslator,
    )
    const vaults = createVaults({
      suggestVaultPath: suggest(PATH),
      openRemoteVault: () => ({
        error: WIRE_ERROR_CODE.UNAVAILABLE,
        detail: 'error.folderMissing',
        params: { name: 'Books' },
      }),
    })

    expect(await vaults.createSyncedVault(BOOKS)).toStrictEqual({
      ok: false,
      error: 'The folder of Books is missing',
    })
  })
})
