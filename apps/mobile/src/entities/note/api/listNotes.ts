import type { MobileClients } from '@/shared/api/clients'
import { compareNoteRows, createNoteRow, type NoteRow } from '../lib/noteRow'

/** Every note of the vault, found by listing each folder from the root, each note once. */
export async function listNotes(files: MobileClients['files']): Promise<NoteRow[]> {
  const notes = new Set<string>()
  const folders = ['']
  for (let folder = folders.pop(); folder !== undefined; folder = folders.pop()) {
    const answer = await files.listFiles(folder === '' ? {} : { path: folder })
    for (const entry of answer.entries) {
      if (entry.isFolder) folders.push(entry.path)
      else if (entry.isNote) notes.add(entry.path)
    }
  }
  return [...notes].map(createNoteRow).sort(compareNoteRows)
}
