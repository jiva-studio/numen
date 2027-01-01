import { asValue, type VaultAttachments } from '@numen/plugin-sdk'
import { afterEach, expect, it, vi } from 'vitest'
import { createPictures } from './picture'

afterEach(() => vi.unstubAllGlobals())

function drawImage(files: VaultAttachments) {
  const { renderer, refresh } = createPictures(files)
  const element = document.createElement('span')
  const controller = new AbortController()
  const source = '![Lake](lake.png)'
  const result = renderer.render(
    { source, text: source, isReadOnly: true, path: 'Survey/Day.md', language: '' },
    element,
    controller.signal,
  )
  return { element, refresh, controller, result }
}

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
  refresh(['Survey/lake.png'])
  await vi.waitFor(() => expect(element.querySelector('img')?.src).toBe('blob:new'))
  controller.abort()
  handle?.dispose()
  expect(revokeObjectURL.mock.calls).toEqual([['blob:old'], ['blob:new']])
  refresh()
  expect(files.readBytes).toHaveBeenCalledTimes(2)
})
