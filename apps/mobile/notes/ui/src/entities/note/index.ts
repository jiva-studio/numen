import type { NoteApi as NoteFiles } from './lib/note'
import type { createOpenNote } from './model/createOpenNote'

export { createNoteApi, createNoteResolver, createOpeningPathReader } from './api/notes'
export { createPhoneVaultNotes } from './api/vaultNotes'
export type { NoteLink, NoteRequest, NoteRole } from './lib/note'
export { createNoteRow, getNoteRef } from './lib/noteRow'
export { createOpenNote } from './model/createOpenNote'
export { createEditedText } from './model/createEditedText'
export { useRecentNotes, type RecentStorage } from './model/useRecentNotes'

type NoteSession = ReturnType<typeof createOpenNote> & { readonly release: () => void }

export interface NoteApi extends NoteFiles {
  readonly openNote?: (path: string) => NoteSession
}
