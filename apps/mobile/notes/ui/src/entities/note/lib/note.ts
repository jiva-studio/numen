import type { Result } from '@numen/result'
import type { Ref } from 'vue'

export interface NoteSession {
  readonly prose: Ref<string>
  readonly isReading: Ref<boolean>
  hasEdits(): boolean
  read(): Promise<Result<null>>
  refresh(): Promise<void>
  keep(): Promise<Result<null>>
  keepExisting(): Promise<Result<null>>
  keepEdits(): Promise<Result<null>>
  release(): void
}

/** The file a note was read from or written to, as the core last saw it. */
export interface NoteStamp {
  readonly path: string
  readonly size: bigint
  readonly mtime: bigint
  readonly hash: string
}

/** What a caller last saw of a note: its prose and the file it came out of, null when the core named none. */
export interface NoteBaseline {
  readonly prose: string
  readonly stamp: NoteStamp | null
}

/** A note as the core returned it; the stamp is absent when the core named no file. */
export interface NoteRead {
  readonly prose: string
  readonly stamp: NoteStamp | null
}

/** The answer to a read or a write of a note the vault does not have. */
interface MissingNote {
  readonly ok: false
  readonly error: string
  readonly isMissing: true
}

/** What a new note is to the note it is made from. */
export type NoteRole = 'parent' | 'child' | 'jump'

/** What a part of the app asks of the screen of the vault: to open a note, or to ask the title of a new one. */
export type NoteRequest = { readonly path: string } | { readonly isNewNote: true }

/** The note a new one is made from, and what the new one is to it. */
export interface NoteLink {
  readonly from: string
  readonly role: NoteRole
}

/** The calls of the note service, in the window's own types. */
export interface NoteApi {
  /** Acquires the same note as any mounted view of this path in the current vault. */
  openNote?(path: string): NoteSession
  /** The note the vault opens on, and null while it has none. */
  getOpeningPath(): Promise<string | null>
  readNote(path: string): Promise<Result<NoteRead> | MissingNote>
  /**
   * Writes the note and returns the file written. A version of the note that is not `baseline` is first kept in a
   * conflict copy beside it. Null makes a note that is missing, which a write with a baseline does not.
   */
  writeNote(
    path: string,
    prose: string,
    baseline: NoteBaseline | null,
  ): Promise<Result<NoteStamp | null> | MissingNote>
  /** The paths of the notes at the `note://` addresses, by address; an address that reaches no note has none. */
  findNotePaths(addresses: readonly string[], from?: string): Promise<ReadonlyMap<string, string>>
  /** Makes a note called `title` at the top of the vault and returns where it is filed. */
  createNote(title: string): Promise<Result<string>>
  /** Makes a note called `title` that is the `role` of the note at `from`, and returns where it is filed. */
  createRelatedNote(from: string, role: NoteRole, title: string): Promise<Result<string>>
}
