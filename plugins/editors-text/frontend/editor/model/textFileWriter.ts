import type { Ref } from 'vue'
import type { FileConflict, FileFailure } from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import { joinLines } from '../lib/lineBreak'
import type { TextDocument, TextFileSnapshot } from './textFileSnapshot'

export interface TextFileWriterOptions {
  readonly path: string
  readonly files: TextFiles
  readonly snapshot: TextFileSnapshot
  readonly conflict: Ref<FileConflict>
  readonly failure: Ref<FileFailure | null>
  /** Called once a run of writes has ended and a check of the disk was asked for while it ran. */
  readonly onIdleCheck: () => Promise<void>
}

/**
 * Writes the whole text after each edit, one write at a time, each over the fingerprint the read or the
 * write before answered. A write the file refuses as changed pauses the writes until the conflict is settled.
 */
export function createTextFileWriter(options: TextFileWriterOptions) {
  const { path, files, snapshot, conflict, failure, onIdleCheck } = options
  let running: Promise<void> | null = null
  let isCheckWaiting = false

  async function settleChanged(): Promise<void> {
    const read = await files.readText(path)
    if (read.ok) {
      snapshot.onDisk = read.value
      conflict.value = 'stale'
    } else if (read.error === 'notFound') {
      snapshot.onDisk = null
      conflict.value = 'gone'
    } else {
      failure.value = read.error
    }
  }

  async function writeOnce(edited: TextDocument): Promise<boolean> {
    const lines = edited.getLines()
    snapshot.generation += 1
    const written = await files.writeText(
      path,
      joinLines(lines, snapshot.lineBreak),
      snapshot.baseline,
    )
    if (written.ok) {
      snapshot.baseline = written.value
      snapshot.saved = lines.join('\n')
      snapshot.isWriteForced = false
      failure.value = null
      return true
    }
    if (written.error === 'changed') await settleChanged()
    else failure.value = written.error
    return false
  }

  // The first await lets `save` hold the run before it can end. `running` is cleared with no await after the
  // last look at the editor, so an edit either finds the loop running and is written by it, or starts the next.
  async function runWrites(): Promise<void> {
    await Promise.resolve()
    try {
      let isWritten = true
      while (isWritten && snapshot.shown && conflict.value === null && snapshot.isDirty())
        isWritten = await writeOnce(snapshot.shown)
    } catch {
      failure.value = 'unreachable'
    }
    running = null
    if (isCheckWaiting) {
      isCheckWaiting = false
      await onIdleCheck()
    }
  }

  return {
    /** Writes what the editor holds and the file does not, and answers when nothing is left to write. */
    save(): Promise<void> {
      running ??= runWrites()
      return running
    },

    /** Whether a run of writes is going; if it is, the check of the disk happens when it ends. */
    deferCheck(): boolean {
      if (running) isCheckWaiting = true
      return running !== null
    },
  }
}
