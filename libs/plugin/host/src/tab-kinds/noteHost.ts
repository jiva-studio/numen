import type { VaultNotes, WorkspaceHost } from '@numen/plugin-sdk'

/**
 * The window's store of open notes, by the id of the tab each is open in: it writes after typing
 * settles, against the file the tab read. The other version of a file that changed on disk is kept
 * in a conflict copy, and the text of a removed file is held.
 */
export interface NoteBuffer {
  open(id: string, path: string): void
  reload(id: string, path: string): void
  /** Writes what is unsaved and closes the note; answers false and keeps it open where that failed. */
  close(id: string): Promise<boolean>
  /** Closes the note without writing it, when its file was moved to the trash. */
  discard(id: string): void
  setBody(id: string, body: string): void
  save(id: string): void
  /** Writes the text on screen as the file again, when the file was removed. */
  keep(id: string): void
  /** Gives up the unsaved text for the version on disk, or the text last saved where it cannot be read. */
  take(id: string): void
  /** Whether the note has text that a failed write or a removed file left out of the vault. */
  hasUnsavedText(id: string): boolean
  flushPending(id: string): Promise<void>
  getOpenNote(id: string): {
    readonly path: string
    readonly body: string
    readonly state: string
    readonly isReadOnly?: boolean
  }
  getErrorMessage(id: string): string
}

/** Reads the text of a note, or the error that kept it from being read. */
export type NoteReader = (
  path: string,
) => Promise<{ body?: string; error?: string } | string | undefined>

/** Writes the text of a note. */
export type NoteWriter = (path: string, body: string) => Promise<void>

/**
 * What the tab kinds of a plugin read of the window: its workspace, the notes of the vault and how
 * a link between them resolves, and how a note is read, written and held in the store of open notes.
 */
export interface TabKindHost {
  readonly window: { readonly getWorkspace: () => WorkspaceHost | undefined }
  readonly vault: {
    readonly getNotes: () => VaultNotes | undefined
    readonly resolveLink: (from: string, address: string) => Promise<string>
  }
  readonly kinds: {
    readonly getNoteBuffer: () => NoteBuffer | undefined
    readonly readNote: NoteReader | undefined
    readonly writeNote: NoteWriter | undefined
  }
}
