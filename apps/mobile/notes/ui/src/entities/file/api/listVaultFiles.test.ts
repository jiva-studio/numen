/**
 * The files of the vault as the phone lists them, read through the real file client from a FileService held in
 * memory.
 */
import { describe, expect, it } from 'vitest'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createFileApi } from './files'

type Entry = {
  path: string
  name: string
  isFolder?: boolean
  isNote?: boolean
  isAbsent?: boolean
  modifiedUnixMs?: bigint
}

function createVault(folders: Readonly<Record<string, readonly Entry[]>>) {
  const asked: string[] = []
  const transport = createCoreTransport({
    files: {
      listFiles: (request) => {
        asked.push(request.path)
        return { entries: (folders[request.path] ?? []).map((entry) => ({ ...entry })) }
      },
    },
  })
  return { api: createFileApi(createMobileClients(transport), 'test.history'), asked }
}

describe('createFileApi.listVaultFiles', () => {
  it('lists the files of the root and of every folder, each with its title, folder and kind', async () => {
    const { api } = createVault({
      '': [
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
        { path: 'Recipes', name: 'Recipes', isFolder: true },
      ],
      Recipes: [
        { path: 'Recipes/Bread.md', name: 'Bread.md', isNote: true },
        { path: 'Recipes/Winter', name: 'Winter', isFolder: true },
      ],
      'Recipes/Winter': [{ path: 'Recipes/Winter/soup.jpg', name: 'soup.jpg' }],
    })

    expect(await api.listVaultFiles()).toStrictEqual([
      {
        path: 'Recipes/Bread.md',
        title: 'Bread',
        folder: 'Recipes',
        kind: 'text',
        isNote: true,
        isAbsent: false,
      },
      {
        path: 'Cooking.md',
        title: 'Cooking',
        folder: '',
        kind: 'text',
        isNote: true,
        isAbsent: false,
      },
      {
        path: 'Recipes/Winter/soup.jpg',
        title: 'soup.jpg',
        folder: 'Recipes/Winter',
        kind: 'image',
        isNote: false,
        isAbsent: false,
      },
    ])
  })

  it('lists a file that is not downloaded with its mark, and leaves out the folders', async () => {
    const { api } = createVault({
      '': [
        { path: 'Guide.pdf', name: 'Guide.pdf', isAbsent: true },
        { path: 'Talk.m4a', name: 'Talk.m4a' },
        { path: 'Recipes', name: 'Recipes', isFolder: true },
        { path: 'LICENSE', name: 'LICENSE' },
      ],
    })

    expect(
      (await api.listVaultFiles()).map(({ path, kind, isNote, isAbsent }) => ({
        path,
        kind,
        isNote,
        isAbsent,
      })),
    ).toStrictEqual([
      { path: 'Guide.pdf', kind: 'document', isNote: false, isAbsent: true },
      { path: 'LICENSE', kind: 'other', isNote: false, isAbsent: false },
      { path: 'Talk.m4a', kind: 'audio', isNote: false, isAbsent: false },
    ])
  })

  it('lists the time of the last change of a file, and none where the vault does not know it', async () => {
    const { api } = createVault({
      '': [
        { path: 'Bread.md', name: 'Bread.md', isNote: true, modifiedUnixMs: 1_798_000_000_000n },
        { path: 'Soup.md', name: 'Soup.md', isNote: true, modifiedUnixMs: 0n },
      ],
    })

    const [bread, soup] = await api.listVaultFiles()
    expect(bread?.modifiedUnixMs).toBe(1_798_000_000_000)
    expect(soup).not.toHaveProperty('modifiedUnixMs')
  })

  it('lists a file once when a folder lists it twice', async () => {
    const { api } = createVault({
      '': [
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
      ],
    })

    expect((await api.listVaultFiles()).map((file) => file.path)).toStrictEqual(['Cooking.md'])
  })

  it('orders files of one title by their path', async () => {
    const { api } = createVault({
      '': [
        { path: 'Soup.md', name: 'Soup.md', isNote: true },
        { path: 'Winter', name: 'Winter', isFolder: true },
        { path: 'Autumn', name: 'Autumn', isFolder: true },
      ],
      Winter: [{ path: 'Winter/Soup.md', name: 'Soup.md', isNote: true }],
      Autumn: [{ path: 'Autumn/Soup.md', name: 'Soup.md', isNote: true }],
    })

    expect((await api.listVaultFiles()).map((file) => file.path)).toStrictEqual([
      'Autumn/Soup.md',
      'Soup.md',
      'Winter/Soup.md',
    ])
  })

  it('lists nothing for an empty vault', async () => {
    const { api, asked } = createVault({})

    expect(await api.listVaultFiles()).toStrictEqual([])
    expect(asked).toStrictEqual([''])
  })
})
