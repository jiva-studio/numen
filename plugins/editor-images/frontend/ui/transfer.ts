import { isWebAddress } from '@numen/plugin-sdk'
import { getImageType } from '../lib/paths'

function isImage(file: File): boolean {
  return file.type.startsWith('image/') || (!file.type && !!getImageType(file.name))
}

/** Files and clipboard image items take precedence over the source page's URL. */
interface Transfer {
  readonly files: ArrayLike<File>
  readonly items: ArrayLike<Pick<DataTransferItem, 'type' | 'getAsFile'>>
  getData(type: string): string
}

export function readTransfer(data: Transfer): readonly (File | string)[] {
  if (
    data.getData('text/tab-separated-values') ||
    data.getData('text/plain').includes('\t') ||
    /<table[\s>]/iu.test(data.getData('text/html'))
  ) {
    return []
  }
  const files = Array.from(data.files).filter(isImage)
  if (files.length) return files
  for (const item of Array.from(data.items)) {
    if (!item.type.startsWith('image/')) continue
    const file = item.getAsFile()
    if (file) files.push(file)
  }
  if (files.length) return files
  const uris = data.getData('text/uri-list').split(/\r?\n/u)
  return uris
    .map((uri) => uri.trim())
    .filter((uri) => {
      if (!isWebAddress(uri)) return false
      return !!getImageType(new URL(uri).pathname)
    })
}

export function pickImages(owner: Document): Promise<readonly File[]> {
  const input = owner.createElement('input')
  input.type = 'file'
  input.accept = 'image/*'
  input.multiple = true
  return new Promise((resolve) => {
    input.addEventListener('change', () => resolve(Array.from(input.files ?? []).filter(isImage)))
    input.addEventListener('cancel', () => resolve([]))
    input.click()
  })
}
