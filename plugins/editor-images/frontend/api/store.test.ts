import { asFailure, asValue, getFileName, type VaultEntry } from '@numen/plugin-sdk'
import { expect, it, vi } from 'vitest'
import { saveImage } from './store'

const image = { name: 'lake.png', type: 'image/png', bytes: new Uint8Array([1, 2]) }

function createFiles(content: Uint8Array, count = 1, isAbsent = false) {
  const files = new Map([['Lake/lake.png', content]])
  for (let number = 2; number <= count; number++) {
    files.set(`Lake/lake-${number}.png`, content)
  }
  return {
    list: vi.fn(async (): Promise<VaultEntry[]> =>
      [...files.keys()].map((path) => ({
        name: getFileName(path),
        path,
        isFolder: false,
        isNote: false,
        type: 'note',
        isAbsent: isAbsent && path === 'Lake/lake.png',
      })),
    ),
    readBytes: vi.fn(async (path: string) => asValue(files.get(path) ?? new Uint8Array())),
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
  expect(files.createBytes).not.toHaveBeenCalled()
})

it('skips occupied names and unavailable files with a single write', async () => {
  const files = createFiles(new Uint8Array([3, 4]), 99, true)
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual(
    asValue('lake-100.png'),
  )
  expect(files.list).toHaveBeenCalledExactlyOnceWith('Lake')
  expect(files.readBytes).not.toHaveBeenCalled()
  expect(files.createBytes).toHaveBeenCalledExactlyOnceWith('Lake/lake-100.png', image.bytes)
})

it('reuses an uploaded numbered file after an interrupted insertion', async () => {
  const files = createFiles(new Uint8Array([3, 4]))
  await saveImage(files, 'Lake/Survey.md', image, () => true)
  files.readBytes.mockClear()
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual(asValue('lake-2.png'))
  expect(files.readBytes).toHaveBeenCalledExactlyOnceWith('Lake/lake-2.png')
  expect(files.createBytes).toHaveBeenCalledTimes(1)
})

it('checks the current bytes when the file has changed since the upload', async () => {
  const files = createFiles(new Uint8Array([3, 4]))
  await saveImage(files, 'Lake/Survey.md', image, () => true)
  files.readBytes.mockResolvedValueOnce(asValue(new Uint8Array([2, 1])))
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual(asValue('lake-3.png'))
})

it('skips a file that is still downloading even when its name matches', async () => {
  const files = createFiles(image.bytes)
  const entries = await files.list()
  files.list.mockResolvedValueOnce(entries.map((entry) => ({ ...entry, isDownloading: true })))
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual(asValue('lake-2.png'))
  expect(files.readBytes).not.toHaveBeenCalled()
})

it('tries the next name when another writer claims the free path', async () => {
  const files = createFiles(new Uint8Array([3, 4]))
  files.createBytes.mockResolvedValueOnce(asFailure('alreadyExists'))
  expect(await saveImage(files, 'Lake/Survey.md', image, () => true)).toEqual(asValue('lake-3.png'))
  expect(files.createBytes).toHaveBeenCalledTimes(2)
})

it('stops before writing a file when the editor has closed', async () => {
  const files = createFiles(image.bytes)
  expect(await saveImage(files, 'Lake/Survey.md', image, () => false)).toEqual({
    ok: false,
    error: 'cancelled',
  })
  expect(files.createBytes).not.toHaveBeenCalled()
})
