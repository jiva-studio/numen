/**
 * Domain types for flashcard deck and card model open buffers.
 */
import type { Result } from '@numen/plugin-sdk'
import type { NoteContents, NoteResult } from './noteResult'

export type NoteErrorCode =
  | 'tooLarge'
  | 'bodyUnwritable'
  | 'notANote'
  | 'notText'
  | 'unreadable'
  | 'unreachable'
  /** The file changed at every attempt to write it, or no conflict copy could be named. */
  | 'changed'

export type State = 'loading' | 'clean' | 'unsaved' | 'saving' | 'gone' | 'error'

export interface NoteBaseline {
  readonly prose: string
  readonly stat: string
}

type WriteResult = Result<NoteContents, string>

export interface OpenNote {
  readonly path: string
  readonly body: string
  readonly state: State
  readonly error: NoteErrorCode | null
  readonly isRead: boolean
  /** Whether the text was not saved by its last write, or belongs to a removed file. */
  readonly hasUnsavedText: boolean
}

/** The files of a vault. A body read from a file can differ from the text sent to it and still be the same text. */
export interface Notes {
  read(path: string): Promise<NoteResult>
  write(path: string, body: string, observed: NoteBaseline | null): Promise<WriteResult>
  isSameText(read: string, sent: string): boolean
}

export interface OpenNotesOptions {
  limits?: { debounceMs?: number; maxWaitMs?: number }
  onReplaced?: (path: string) => void
}
