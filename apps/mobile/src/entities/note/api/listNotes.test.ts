/**
 * The notes of the vault as the phone lists them, read through the real file client from a FileService held in
 * memory.
 */
import { describe, expect, it } from 'vitest'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { listNotes } from './listNotes'

type Entry = { path: string; name: string; isFolder?: boolean; isNote?: boolean; isAbsent?: boolean }

/** A vault of folders by path, each with its entries; the root is the empty path. */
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
  return { files: createMobileClients(transport).files, asked }
}

describe('listNotes', () => {
  it('lists the notes of the root and of every folder, each with its title and folder', async () => {
    const { files } = createVault({
      '': [
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
        { path: 'Recipes', name: 'Recipes', isFolder: true },
      ],
      Recipes: [
        { path: 'Recipes/Bread.md', name: 'Bread.md', isNote: true },
        { path: 'Recipes/Winter', name: 'Winter', isFolder: true },
      ],
      'Recipes/Winter': [{ path: 'Recipes/Winter/Soup.md', name: 'Soup.md', isNote: true }],
    })

    expect(await listNotes(files)).toStrictEqual([
      { path: 'Recipes/Bread.md', title: 'Bread', folder: 'Recipes' },
      { path: 'Cooking.md', title: 'Cooking', folder: '' },
      { path: 'Recipes/Winter/Soup.md', title: 'Soup', folder: 'Recipes/Winter' },
    ])
  })

  it('leaves out folders and files that are not notes', async () => {
    const { files } = createVault({
      '': [
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
        { path: 'Guide.pdf', name: 'Guide.pdf', isAbsent: true },
        { path: 'Bread.jpg', name: 'Bread.jpg' },
        { path: 'Recipes', name: 'Recipes', isFolder: true },
      ],
    })

    expect((await listNotes(files)).map((row) => row.path)).toStrictEqual(['Cooking.md'])
  })

  it('lists a note once when a folder lists it twice', async () => {
    const { files } = createVault({
      '': [
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
        { path: 'Cooking.md', name: 'Cooking.md', isNote: true },
      ],
    })

    expect((await listNotes(files)).map((row) => row.path)).toStrictEqual(['Cooking.md'])
  })

  it('orders notes of one title by their path', async () => {
    const { files } = createVault({
      '': [
        { path: 'Soup.md', name: 'Soup.md', isNote: true },
        { path: 'Winter', name: 'Winter', isFolder: true },
        { path: 'Autumn', name: 'Autumn', isFolder: true },
      ],
      Winter: [{ path: 'Winter/Soup.md', name: 'Soup.md', isNote: true }],
      Autumn: [{ path: 'Autumn/Soup.md', name: 'Soup.md', isNote: true }],
    })

    expect((await listNotes(files)).map((row) => row.path)).toStrictEqual([
      'Autumn/Soup.md',
      'Soup.md',
      'Winter/Soup.md',
    ])
  })

  it('lists nothing for an empty vault', async () => {
    const { files, asked } = createVault({})

    expect(await listNotes(files)).toStrictEqual([])
    expect(asked).toStrictEqual([''])
  })
})
