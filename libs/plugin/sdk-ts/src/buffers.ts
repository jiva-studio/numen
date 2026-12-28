import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { Disposable } from './types'
import type { FileText } from './workspace'

// UnsavedBuffer is text a buffer could not write, and the two ways the person settles it.
export interface UnsavedBuffer {
  readonly name: string
  // Writes the text again over the file.
  keep(this: void): Promise<void>
  // Gives the text up and takes the file's version.
  take(this: void): Promise<void>
}

// UnsavedBuffersError is what FileBuffers.flush rejects with when text stays unwritten. The window
// stops the quit and shows the person each buffer in `unsaved` by its name, such as a file path, with
// the plugin it belongs to. The window fills in `pluginId`, so a plugin may leave it empty.
export class UnsavedBuffersError extends Error {
  readonly unsaved: readonly UnsavedBuffer[]
  readonly pluginId: string

  constructor(unsaved: readonly UnsavedBuffer[], pluginId = '') {
    super(`The text of ${unsaved.map((one) => one.name).join(', ')} was not written`)
    this.name = 'UnsavedBuffersError'
    this.unsaved = unsaved
    this.pluginId = pluginId
  }
}

// isUnsavedBuffersError tells the error of any copy of the SDK, since a plugin may bundle its own.
export function isUnsavedBuffersError(error: unknown): error is UnsavedBuffersError {
  return error instanceof Error && 'unsaved' in error && Array.isArray(error.unsaved)
}

// FileBuffers are the open files of one kind a plugin's tabs edit.
export interface FileBuffers {
  // Writes the unwritten text. It rejects with an UnsavedBuffersError when text stays unwritten, so the
  // window does not quit on it and shows the person what is unsaved.
  flush(this: void): Promise<void>
}

// BufferEditor is what an editor gives the window so that the window saves the file it edits.
export interface BufferEditor {
  // Reads the file. The error 'notFound' says that there is no file: the first read then opens an empty text,
  // which the first write makes a file of, and a later read pauses the saving.
  read(this: void, path: string): Promise<Result<FileText, string>>
  // Writes the text over the version last read or written, or makes the file where that is null, and answers
  // the fingerprint of the file written. The vault puts any other version beside the file in a conflict copy.
  // The error 'notFound' says that the file is gone.
  write(
    this: void,
    path: string,
    text: string,
    baseline: FileText | null,
  ): Promise<Result<string, string>>
  // Whether the text found in the file is the text sent to it by a write that got no answer.
  isSameText(this: void, found: string, sent: string): boolean
  // Answers the text on screen. The window asks for it when it needs the text, not at every edit.
  getText(this: void): string
  // Whether a changed file may replace the text on screen now. The window asks again a moment after a false.
  canReplaceText(this: void): boolean
  // Shows the text in place of the text on screen.
  replaceText(this: void, text: string): void
}

// BufferState is what an open file shows of its saving.
export interface BufferState {
  // The path of the file, which follows a rename.
  readonly path: string
  // 'stuck' is a file that an error keeps from being read or written, 'gone' one that was removed.
  readonly status: 'loading' | 'clean' | 'unsaved' | 'saving' | 'stuck' | 'gone'
  // The error of the read or the write, 'unreachable' where it got no answer, and null where there is none.
  readonly error: string | null
  // Whether the editor has text that a failed write or a removed file left out of the vault.
  readonly hasUnsavedText: boolean
}

// OpenBuffer is one open file, which the window saves after the edits pause.
export interface OpenBuffer {
  readonly state: Readonly<Ref<BufferState>>
  // Tells the window that the person changed the text on screen.
  recordEdit(this: void): void
  // Writes the unsaved text now.
  save(this: void): void
  // Writes the unsaved text, trying again after an error, and answers once no write is on its way.
  flush(this: void): Promise<void>
  // Writes the text on screen again after a failed write, and makes a removed file again.
  keep(this: void): void
  // Gives up the unsaved text for the version on disk, or the text last saved where the file cannot be read.
  take(this: void): void
  // Writes the unsaved text and closes the file. It answers false and keeps the file open where that failed.
  close(this: void): Promise<boolean>
  // Closes the file without writing it, when it was moved to the trash.
  discard(this: void): void
}

// BufferHost saves the files the tabs of a window edit, and finishes the work of a plugin before the window
// quits. The flashcards window and the phone offer none.
export interface BufferHost {
  // Opens the file at `path` for an editor. The window reads it, writes it after the edits pause, follows its
  // renames and the changes of the vault, and at the quit asks the person about text it could not write.
  open(path: string, editor: BufferEditor): OpenBuffer
  // The unwritten buffer contents are written when the window quits, and text that stays unwritten is
  // shown to the person before the window closes.
  track(buffers: FileBuffers): Disposable
  // Work the window finishes before it quits.
  addFlushHandler(handler: () => Promise<void>): Disposable
}
