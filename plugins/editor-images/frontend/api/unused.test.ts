import { getFileName, type VaultEntry } from '@numen/plugin-sdk'
import { expect, it, vi } from 'vitest'
import { findUnusedImages } from './unused'

function createEntry(path: string, isFolder = false): VaultEntry {
  return { path, name: getFileName(path), isFolder, isNote: path.endsWith('.md'), type: 'note' }
}

it('keeps escaped, encoded and responsive image references in use', async () => {
  const names = [
    'lake&hill.png',
    'lake&amp;hill.png',
    'lake&aMp;hill.png',
    'lake#4.png',
    'lake_view.png',
    'lake#2.png',
    'lake#3.png',
    'край.png',
    'north.png',
    'south.png',
    'view,wide.png',
    'fallback.png',
    'unused.png',
  ]
  const files = {
    list: async () => [createEntry('Day.md'), ...names.map((name) => createEntry(name))],
    readBytes: vi.fn(),
    createBytes: vi.fn(),
  }
  const body = [
    '![Lake](lake&amp;hill.png) ![View](lake\\_view.png)',
    '![Literal](lake\\&amp;hill.png)',
    '![Literal](lake&aMp;hill.png) ![[lake#4.png#preview.png]]',
    '![Two](lake#2.png) ![[lake#3.png]]',
    '![Edge](краи\u0306.png)',
    '<picture>',
    '<source srcset="north.png 1x, south.png 2x">',
    '<img src="fallback.png" srcset="view,wide.png 600w">',
    '</picture>',
    '',
    '`<img srcset="unused.png 1x">`',
  ].join('\n')
  expect(await findUnusedImages(files, { read: async () => ({ body }) })).toEqual(['unused.png'])
})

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
