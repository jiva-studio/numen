import {
  asFailure,
  asValue,
  type Result,
  type VaultAttachments,
  type VaultEntry,
} from '@numen/plugin-sdk'
import { createName, getFolder, getNumberedName } from '../lib/paths'

export interface Upload {
  readonly name: string
  readonly type: string
  readonly bytes: Uint8Array
}

/** Keep only a fingerprint for each upload. A match is confirmed against the current file. */
const uploaded = new WeakMap<VaultAttachments, Map<string, number>>()

function getFingerprint(bytes: Uint8Array): number {
  let value = 0
  for (const byte of bytes) value = (Math.imul(value, 31) + byte) | 0
  return value
}

function getUploads(files: VaultAttachments): Map<string, number> {
  const existing = uploaded.get(files)
  if (existing) return existing
  const entries = new Map<string, number>()
  uploaded.set(files, entries)
  return entries
}

async function hasSameContent(
  files: VaultAttachments,
  entry: VaultEntry,
  bytes: Uint8Array,
  candidate: { fingerprint: number; isOriginal: boolean },
): Promise<boolean> {
  if (entry.isFolder || entry.isAbsent || entry.isDownloading) return false
  const uploads = getUploads(files)
  const previous = uploads.get(entry.path)
  if (previous !== candidate.fingerprint && !(previous === undefined && candidate.isOriginal))
    return false
  const existing = await files.readBytes(entry.path)
  if (!existing.ok) return false
  uploads.set(entry.path, getFingerprint(existing.value))
  return (
    existing.value.length === bytes.length &&
    existing.value.every((byte, index) => byte === bytes[index])
  )
}

/** Reserve a name with an exclusive write. A concurrent writer can claim a free name first. */
export async function saveImage(
  files: VaultAttachments,
  note: string,
  image: Upload,
  isCurrent: () => boolean,
): Promise<Result<string, 'cancelled' | 'writeFailed'>> {
  const folder = getFolder(note)
  if (!isCurrent()) return asFailure('cancelled')
  const original = createName(image.name, image.type)
  const entries = new Map((await files.list(folder)).map((entry) => [entry.name, entry]))
  const hashes = getUploads(files)
  const fingerprint = getFingerprint(image.bytes)
  for (let attempt = 1; isCurrent(); attempt++) {
    const name = getNumberedName(original, attempt)
    const path = folder ? `${folder}/${name}` : name
    const entry = entries.get(name)
    if (entry) {
      const same = await hasSameContent(files, entry, image.bytes, {
        fingerprint,
        isOriginal: attempt === 1,
      })
      if (same) return asValue(name)
      continue
    }
    const saved = await files.createBytes(path, image.bytes)
    if (saved.ok) {
      hashes.set(path, fingerprint)
      return asValue(name)
    }
    if (saved.error !== 'alreadyExists') return asFailure('writeFailed')
  }
  return asFailure('cancelled')
}
