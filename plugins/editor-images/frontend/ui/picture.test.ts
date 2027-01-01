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
  await Promise.resolve()
  expect(element.querySelector('img')?.src).toBe('blob:new')
  controller.abort()
  handle?.dispose()
  expect(revokeObjectURL.mock.calls).toEqual([['blob:old'], ['blob:new']])
  refresh()
  expect(files.readBytes).toHaveBeenCalledTimes(2)
})
