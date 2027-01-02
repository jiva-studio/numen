import { asValue, type VaultAttachments } from '@numen/plugin-sdk'
import { afterEach, expect, it, vi } from 'vitest'
import { createPictures } from './picture'

afterEach(() => vi.unstubAllGlobals())

function drawImage(files: VaultAttachments, source = '![Lake](lake.png)') {
  const { renderer, refresh } = createPictures(files)
  const element = document.createElement('span')
  const controller = new AbortController()
  const result = renderer.render(
    { source, text: source, isReadOnly: true, path: 'Survey/Day.md', language: '' },
    element,
    controller.signal,
  )
  return { element, refresh, controller, result }
}

it('resolves a wiki image in another folder without reading unrelated files', async () => {
  const files: VaultAttachments = {
    list: async (folder) => {
      if (folder === '')
        return [{ name: 'Images', path: 'Images', isFolder: true, isNote: false, type: 'folder' }]
      if (folder === 'Images')
        return [
          {
            name: 'lake.png',
            path: 'Images/lake.png',
            isFolder: false,
            isNote: false,
            type: 'file',
          },
        ]
      return []
    },
    readBytes: vi.fn(async () => asValue(new Uint8Array([1]))),
    createBytes: vi.fn(),
  }
  const { element, result } = drawImage(files, '![[lake.png|300]]')
  const handle = await result
  await vi.waitFor(() => expect(files.readBytes).toHaveBeenCalledExactlyOnceWith('Images/lake.png'))
  expect(element.querySelector('img')?.width).toBe(300)
  handle?.dispose()
})

it.each([
  ['![[pics/lake#2.png]]', 'pics/lake#2.png'],
  ['![[./pics/lake#2.png|300]]', 'Survey/pics/lake#2.png'],
  ['![Lake](pics/lake.png#section)', 'Survey/pics/lake.png'],
])('resolves the file named by %s', async (source, expected) => {
  const files: VaultAttachments = {
    list: vi.fn(),
    readBytes: vi.fn(async () => asValue(new Uint8Array([1]))),
    createBytes: vi.fn(),
  }
  const { result } = drawImage(files, source)
  const handle = await result
  await vi.waitFor(() => expect(files.readBytes).toHaveBeenCalledExactlyOnceWith(expected))
  handle?.dispose()
})

it('refreshes a wiki image immediately when its folder is renamed', async () => {
  let folder = 'Images'
  const files: VaultAttachments = {
    list: async (path) => {
      if (!path)
        return [{ name: folder, path: folder, isFolder: true, isNote: false, type: 'folder' }]
      return [
        {
          name: 'lake.png',
          path: folder + '/lake.png',
          isFolder: false,
          isNote: false,
          type: 'file',
        },
      ]
    },
    readBytes: vi.fn(async () => asValue(new Uint8Array([1]))),
    createBytes: vi.fn(),
  }
  const { refresh, result } = drawImage(files, '![[lake.png]]')
  const handle = await result
  await vi.waitFor(() => expect(files.readBytes).toHaveBeenCalledWith('Images/lake.png'))
  folder = 'Photos'
  refresh(['Images', 'Photos'], ['Images', 'Photos'])
  await vi.waitFor(() => expect(files.readBytes).toHaveBeenLastCalledWith('Photos/lake.png'))
  handle?.dispose()
})

it('draws a missing wiki image when it arrives without replacing the widget', async () => {
  vi.stubGlobal(
    'URL',
    Object.assign(class extends URL {}, {
      createObjectURL: () => 'blob:ready',
      revokeObjectURL: vi.fn(),
    }),
  )
  const entries = [
    { name: 'lake.png', path: 'lake.png', isFolder: false, isNote: false, type: 'file' },
  ]
  const list = vi.fn(async () => entries)
  list.mockResolvedValueOnce([])
  const files = {
    list,
    readBytes: vi.fn(async () => asValue(new Uint8Array([1]))),
    createBytes: vi.fn(),
  }
  const { element, refresh, result } = drawImage(files, '![[lake.png]]')
  const handle = await result
  await vi.waitFor(() => expect(element.querySelector('img')?.className).toBe('cm-picture-lost'))
  refresh(['Survey/Day.md'])
  expect(list).toHaveBeenCalledTimes(1)
  refresh(['lake.png'])
  await vi.waitFor(() => expect(element.querySelector('img')?.src).toBe('blob:ready'))
  expect(list).toHaveBeenCalledTimes(2)
  expect(files.readBytes).toHaveBeenCalledExactlyOnceWith('lake.png')
  handle?.dispose()
})

it('reads the latest image when the vault changes during a download', async () => {
  const createObjectURL = vi.fn(() => 'blob:current')
  const revokeObjectURL = vi.fn()
  vi.stubGlobal('URL', Object.assign(class extends URL {}, { createObjectURL, revokeObjectURL }))
  let finish: (() => void) | undefined
  const readBytes = vi.fn<VaultAttachments['readBytes']>()
  readBytes.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = () => resolve(asValue(new Uint8Array([1])))
      }),
  )
  readBytes.mockResolvedValue(asValue(new Uint8Array([2])))
  const { element, refresh, result } = drawImage({
    readBytes,
    createBytes: vi.fn(),
    list: async () => [],
  })
  refresh(['Survey/lake.png'])
  refresh(['Survey/lake.png'])
  expect(readBytes).toHaveBeenCalledTimes(1)
  finish?.()
  await vi.waitFor(() => expect(element.querySelector('img')?.src).toBe('blob:current'))
  expect(readBytes).toHaveBeenCalledTimes(2)
  expect(createObjectURL).toHaveBeenCalledTimes(1)
  const handle = await result
  handle?.dispose()
  expect(revokeObjectURL).toHaveBeenCalledWith('blob:current')
})

it('refreshes an open image when its file changes and releases the old URL', async () => {
  const createObjectURL = vi.fn().mockReturnValueOnce('blob:old').mockReturnValueOnce('blob:new')
  const revokeObjectURL = vi.fn()
  vi.stubGlobal('URL', Object.assign(class extends URL {}, { createObjectURL, revokeObjectURL }))
  const files: VaultAttachments = {
    readBytes: vi.fn(async () => asValue(new Uint8Array([1]))),
    createBytes: vi.fn(),
    list: async () => [],
  }
  const { element, refresh, controller, result } = drawImage(files)
  const handle = await result
  expect(files.readBytes).toHaveBeenCalledWith('Survey/lake.png')
  expect(element.querySelector('img')?.src).toBe('blob:old')
  refresh(['Survey/Day.md', 'Survey/archive.zip', 'Images/other.png'])
  expect(files.readBytes).toHaveBeenCalledTimes(1)
  refresh(['Survey/lake.png'])
  await vi.waitFor(() => expect(element.querySelector('img')?.src).toBe('blob:new'))
  controller.abort()
  handle?.dispose()
  expect(revokeObjectURL.mock.calls).toEqual([['blob:old'], ['blob:new']])
  refresh()
  expect(files.readBytes).toHaveBeenCalledTimes(2)
})
