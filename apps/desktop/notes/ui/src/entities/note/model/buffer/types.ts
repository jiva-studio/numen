/**
 * The open notes as the window draws them.
 */
import type { BufferState } from '@numen/plugin-host'
import type { NoteErrorCode } from './errorCode'

/** One open note as the window draws it. */
export interface OpenNote {
  readonly path: string
  readonly body: string
  readonly state: BufferState['status']
  readonly error: NoteErrorCode | null
  readonly isReadOnly: boolean
}

/** What the window hands the store of open notes, beside the vault itself. */
export interface OpenNotesOptions {
  /** Whether the vault the notes are in cannot be written. */
  isReadOnly?(this: void): boolean
}
