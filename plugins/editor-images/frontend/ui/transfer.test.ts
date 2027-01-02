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

it('leaves normal web pages to the editor and accepts an image with a query', () => {
  expect(readTransfer(createTransfer([], [], 'https://example.org/page?photo=lake.png'))).toEqual(
    [],
  )
  const image = 'https://example.org/lake.PNG?size=200#preview'
  expect(readTransfer(createTransfer([], [], image))).toEqual([image])
})

it.each([
  ['text/plain', 'A\tB\n1\t2'],
  ['text/html', '<table><tr><td>1</td></tr></table>'],
  ['text/tab-separated-values', 'A\tB'],
])('leaves spreadsheet data in %s to the editor even with an image preview', (format, text) => {
  const file = new File(['bytes'], 'preview.png', { type: 'image/png' })
  const data = {
    ...createTransfer([file], [], ''),
    getData: (type: string) => (type === format ? text : ''),
  }
  expect(readTransfer(data)).toEqual([])
})
