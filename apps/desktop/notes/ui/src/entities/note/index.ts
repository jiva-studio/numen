/** A note of the vault: its contents, who it is joined to, and the tab it is open in. */
export { getNoteIcon } from './model/noteIcon'
export type { NoteEdit, NoteResult, WriteResult } from './lib/note'
export { convertErrorCode, useOpenNotes, flattenOpenNotes } from './model/buffer'
export type { NoteBufferApi } from './model/buffer'
export { createNoteWriter } from './model/maker'
export { useOpeningNote } from './model/useOpeningNote'
export type { NoteCreator, NoteMakingApi } from './model/maker'
export { createLinkApi, createNoteApi, type NoteApi } from './api/notes'
