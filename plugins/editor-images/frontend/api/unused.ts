import type { VaultAttachments, VaultNotes } from '@numen/plugin-sdk'
import { collectReferences } from '../lib/image'
import { getImageType } from '../lib/paths'
import { t } from '../lib/t'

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
      else if (entry.isNote) {
        const note = await notes.read(entry.path)
        if (note.error) throw new Error(t('error.scan'))
        collectReferences(entry.path, note.body, used)
      } else if (getImageType(entry.path)) images.add(entry.path)
    }
  }
  return [...images].filter((path) => !used.has(path)).sort()
}
