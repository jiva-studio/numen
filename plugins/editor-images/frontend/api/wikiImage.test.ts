import { getFileName, type VaultEntry } from '@numen/plugin-sdk'
import { expect, it, vi } from 'vitest'
import { createImageIndex } from './wikiImage'

function createEntry(path: string, isFolder = false): VaultEntry {
  return { path, name: getFileName(path), isFolder, isNote: false, type: 'file' }
}

it('shares one scan across concurrent pictures and subsequent renders', async () => {
  const folders = Array.from({ length: 200 }, (_, index) => createEntry(`dir-${index}`, true))
  const pictures = Array.from({ length: 20 }, (_, index) => createEntry(`dir-199/${index}.png`))
  const list = vi.fn(async (folder: string) => {
    if (!folder) return folders
    return folder === 'dir-199' ? pictures : []
  })
  const index = createImageIndex({ list, readBytes: vi.fn(), createBytes: vi.fn() })
  const findAll = () => Promise.all(pictures.map(({ name }) => index.find('dir-0/Day.md', name)))
  const expected = pictures.map(({ path }) => path)
  expect(await findAll()).toEqual(expected)
  expect(await findAll()).toEqual(expected)
  expect(list).toHaveBeenCalledTimes(201)
  index.invalidate(['dir-199/0.png'])
  expect(await findAll()).toEqual(expected)
  expect(list).toHaveBeenCalledTimes(202)
  expect(list).toHaveBeenLastCalledWith('dir-199')
})

it('discovers an image in a new nested folder from the file event alone', async () => {
  let isPresent = false
  const index = createImageIndex({
    list: async (path) => {
      if (!isPresent) return []
      if (!path) return [createEntry('New', true)]
      if (path === 'New') return [createEntry('New/Photos', true)]
      return [createEntry('New/Photos/lake.png')]
    },
    readBytes: vi.fn(),
    createBytes: vi.fn(),
  })
  expect(await index.find('Day.md', 'lake.png')).toBeUndefined()
  isPresent = true
  index.invalidate(['New/Photos/lake.png'])
  expect(await index.find('Day.md', 'lake.png')).toBe('New/Photos/lake.png')
})

it('prefers a nearby picture and breaks ties by vault path', async () => {
  const index = createImageIndex({
    list: async (folder) => {
      if (!folder) return [createEntry('B', true), createEntry('A', true)]
      return [createEntry(`${folder}/lake.png`)]
    },
    readBytes: vi.fn(),
    createBytes: vi.fn(),
  })
  expect(await index.find('B/Day.md', 'lake.png')).toBe('B/lake.png')
  expect(await index.find('B/Trips/Day.md', 'lake.png')).toBe('B/lake.png')
  expect(await index.find('Day.md', 'lake.png')).toBe('A/lake.png')
})

it('discards a pending listing when the active vault changes', async () => {
  let finish: (() => void) | undefined
  const list = vi.fn<(folder: string) => Promise<VaultEntry[]>>()
  list.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = () => resolve([createEntry('old.png')])
      }),
  )
  list.mockResolvedValue([createEntry('new.png')])
  const index = createImageIndex({ list, readBytes: vi.fn(), createBytes: vi.fn() })
  const pending = index.find('Day.md', 'old.png')
  index.invalidate()
  expect(await index.find('Day.md', 'new.png')).toBe('new.png')
  finish?.()
  expect(await pending).toBeUndefined()
  expect(list).toHaveBeenCalledTimes(2)
})
