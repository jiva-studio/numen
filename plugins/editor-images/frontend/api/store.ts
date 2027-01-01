import { asFailure, asValue, type Result, type VaultAttachments } from '@numen/plugin-sdk'
import { createName, getFolder } from '../lib/paths'

export interface Upload {
  readonly name: string
  readonly type: string
  readonly bytes: Uint8Array
}

/** A retry after a tab closes may find the file that was saved on the first attempt. */
export async function saveImage(
  files: VaultAttachments,
  note: string,
  image: Upload,
  isCurrent: () => boolean,
): Promise<Result<string, 'cancelled' | 'writeFailed'>> {
  const folder = getFolder(note)
  for (let attempt = 1; isCurrent(); attempt++) {
    const name = createName(image.name, image.type, attempt)
    const path = folder ? `${folder}/${name}` : name
    const saved = await files.createBytes(path, image.bytes)
    if (saved.ok) return asValue(name)
    if (saved.error !== 'alreadyExists') return asFailure('writeFailed')
    if (!isCurrent()) break
    const existing = await files.readBytes(path)
    if (
      existing.ok &&
      existing.value.length === image.bytes.length &&
      existing.value.every((byte, index) => byte === image.bytes[index])
    ) {
      return asValue(name)
    }
  }
  return asFailure('cancelled')
}
