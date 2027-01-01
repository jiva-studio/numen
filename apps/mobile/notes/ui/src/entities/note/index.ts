import type { NoteApi as NoteFiles } from './lib/note'
import type { createOpenNote } from './model/createOpenNote'

export { createNoteApi, createNoteResolver, createOpeningPathReader } from './api/notes'
export { createPhoneVaultNotes } from './api/vaultNotes'
export type { NoteLink, NoteRequest, NoteRole } from './lib/note'
export { createNoteRow, getNoteRef } from './lib/noteRow'
export { createOpenNote } from './model/createOpenNote'
export { useRecentNotes, type RecentStorage } from './model/useRecentNotes'

type NoteSession = ReturnType<typeof createOpenNote> & { readonly release: () => void }

export interface NoteApi extends NoteFiles {
  /** Acquires the same note as any mounted view of this path in the current vault. */
  readonly openNote?: (path: string) => NoteSession
}
