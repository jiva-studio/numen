import { getFileName, type VaultEntry } from '@numen/plugin-sdk'
import { expect, it, vi } from 'vitest'
import { findUnusedImages } from './unused'

function createEntry(path: string, isFolder = false): VaultEntry {
  return { path, name: getFileName(path), isFolder, isNote: path.endsWith('.md'), type: 'note' }
}

it('keeps all images named by an unqualified embed and only the linked path of a Markdown image', async () => {
  const files = {
    list: async (folder: string) =>
      folder
        ? [createEntry('Lake/photo.png'), createEntry('Lake/view.png'), createEntry('Lake/Day.md')]
        : [createEntry('Lake', true), createEntry('photo.png'), createEntry('view.png')],
    readBytes: vi.fn(),
    createBytes: vi.fn(),
  }
  const notes = { read: async () => ({ body: '![[Photo.PNG|Lake]] ![View](View.png)' }) }
  expect(await findUnusedImages(files, notes)).toEqual(['view.png'])
  expect(files.readBytes).not.toHaveBeenCalled()
})
