import { getFileName, type VaultAttachments, type VaultNotes } from '@numen/plugin-sdk'
import { collectReferences } from '../lib/image'
import { getImageType } from '../lib/paths'
import { t } from '../lib/t'

async function readReferences(
  notes: Pick<VaultNotes, 'read'>,
  path: string,
  used: Set<string>,
  names: Set<string>,
): Promise<void> {
  const note = await notes.read(path)
  if (note.error) throw new Error(t('error.scan'))
  collectReferences(path, note.body, used, names)
}

/** Every path is relative to the vault. A failed read leaves the answer incomplete. */
export async function findUnusedImages(
  files: VaultAttachments,
  notes: Pick<VaultNotes, 'read'>,
): Promise<string[]> {
  const folders = ['']
  const images = new Set<string>()
  const used = new Set<string>()
  const names = new Set<string>()
  for (const folder of folders) {
    for (const entry of await files.list(folder)) {
      if (entry.isFolder) folders.push(entry.path)
      else if (entry.isNote) await readReferences(notes, entry.path, used, names)
      else if (getImageType(entry.path)) images.add(entry.path)
    }
  }
  const paths = new Set(Array.from(used, (path) => path.toLowerCase()))
  const fileNames = new Set(Array.from(names, (name) => name.toLowerCase()))
  return [...images]
    .filter(
      (path) => !paths.has(path.toLowerCase()) && !fileNames.has(getFileName(path).toLowerCase()),
    )
    .sort()
}
