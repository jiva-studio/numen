import type { VaultAttachments, VaultNotes } from '@numen/plugin-sdk'
import { collectReferences } from '../lib/image'
import { getImageType } from '../lib/paths'
import { t } from '../lib/t'

async function readReferences(notes: VaultNotes, path: string, used: Set<string>): Promise<void> {
  const note = await notes.read(path)
  if (note.error) throw new Error(t('error.scan'))
  collectReferences(path, note.body, used)
}

/** Every path is relative to the vault. A failed read leaves the answer incomplete. */
export async function findUnusedImages(
  files: VaultAttachments,
  notes: VaultNotes,
): Promise<string[]> {
  const folders = ['']
  const images = new Set<string>()
  const used = new Set<string>()
  for (const folder of folders) {
    for (const entry of await files.list(folder)) {
      if (entry.isFolder) folders.push(entry.path)
      else if (entry.isNote) await readReferences(notes, entry.path, used)
      else if (getImageType(entry.path)) images.add(entry.path)
    }
  }
  return [...images].filter((path) => !used.has(path)).sort()
}
