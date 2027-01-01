import { expect, it } from 'vitest'
import { readTransfer } from './transfer'

function createTransfer(
  files: File[],
  items: Pick<DataTransferItem, 'type' | 'getAsFile'>[],
  uri: string,
) {
  return { files, items, getData: (type: string) => (type === 'text/uri-list' ? uri : '') }
}

it('uses the screenshot before an address on the clipboard', () => {
  const file = new File(['bytes'], 'screen.png', { type: 'image/png' })
  expect(readTransfer(createTransfer([file], [], 'https://example.org/page'))).toEqual([file])
})

it('takes the image item when the clipboard has no files', () => {
  const file = new File(['bytes'], 'screen.png', { type: 'image/png' })
  const item = {
    type: 'image/png',
    getAsFile: () => file,
  }
  expect(readTransfer(createTransfer([], [item], 'https://example.org/page'))).toEqual([file])
})

it('uses only web addresses from a URI list', () => {
  const addresses = '# Image\r\nhttps://example.org/lake.png\r\nfile:///lake.png'
  expect(readTransfer(createTransfer([], [], addresses))).toEqual(['https://example.org/lake.png'])
})
