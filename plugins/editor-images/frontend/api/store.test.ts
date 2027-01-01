import { asFailure, asValue, type VaultAttachments } from '@numen/plugin-sdk'
import { expect, it, vi } from 'vitest'
import { saveImage } from './store'

const image = { name: 'lake.png', type: 'image/png', bytes: new Uint8Array([1, 2]) }

function createFiles(content: Uint8Array): VaultAttachments {
  const files = new Map([['Lake/lake.png', content]])
  return {
    list: async () => [],
    readBytes: async (path) => asValue(files.get(path) ?? new Uint8Array()),
    createBytes: vi.fn(async (path: string, bytes: Uint8Array) => {
      if (files.has(path)) return asFailure('alreadyExists' as const)
      files.set(path, bytes)
      return asValue(path)
    }),
  }
}

it('keeps the original file and inserts the next free name', async () => {
  const files = createFiles(new Uint8Array([3, 4]))
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual({
    ok: true,
    value: 'lake-2.png',
  })
  expect(await files.readBytes('Lake/lake.png')).toEqual(asValue(new Uint8Array([3, 4])))
})

it('uses the same file for a retry after the first insertion was interrupted', async () => {
  const files = createFiles(image.bytes)
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual({
    ok: true,
    value: 'lake.png',
  })
  expect(files.createBytes).toHaveBeenCalledTimes(1)
})

it('stops before writing a file when the editor has closed', async () => {
  const files = createFiles(image.bytes)
  expect(await saveImage(files, 'Lake/Survey.md', image, () => false)).toEqual({
    ok: false,
    error: 'cancelled',
  })
  expect(files.createBytes).not.toHaveBeenCalled()
})
