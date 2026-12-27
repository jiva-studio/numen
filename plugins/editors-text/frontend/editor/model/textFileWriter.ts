import type { Ref } from 'vue'
import { getMonotonicNow, getWriteDelay, win } from '@numen/ui'
import type { FileFailure } from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import { joinLines } from '../lib/lineBreak'
import type { TextDocument, TextFileSnapshot } from './textFileSnapshot'

export interface TextFileWriterOptions {
  readonly path: string
  readonly files: TextFiles
  readonly snapshot: TextFileSnapshot
  readonly isGone: Ref<boolean>
  readonly failure: Ref<FileFailure | null>
  readonly onIdleCheck: () => Promise<void>
}

function createPause(save: () => void) {
  let timer: number | undefined
  let since: number | null = null

  const clear = (): void => {
    win.clearTimeout(timer)
    timer = undefined
    since = null
  }

  return {
    clear,
    restart(): void {
      const now = getMonotonicNow()
      const firstEditAt = since ?? now
      clear()
      since = firstEditAt
      timer = win.setTimeout(save, getWriteDelay(firstEditAt, now))
    },
  }
}

/**
 * Writes the whole text after a pause in the edits, one write at a time, each over the fingerprint the read or
 * the write before answered. The vault keeps the version of another program beside the file. A file that is
 * gone is not written until the person makes it again.
 */
export function createTextFileWriter(options: TextFileWriterOptions) {
  const { path, files, snapshot, isGone, failure, onIdleCheck } = options
  let running: Promise<void> | null = null
  let isSaveWaiting = false
  let isCheckWaiting = false
  const pause = createPause(() => {
    save().catch(() => undefined)
  })

  async function checkUnansweredText(): Promise<void> {
    if (snapshot.unanswered === null) return
    const read = await files.readText(path)
    snapshot.settleUnanswered(read.ok ? read.value : null)
  }

  async function sendText(edited: string, lines: readonly string[]) {
    try {
      return await files.writeText(path, joinLines(lines, snapshot.lineBreak), snapshot.baseline)
    } catch (error) {
      snapshot.unanswered = edited
      throw error
    }
  }

  async function writeOnce(shown: TextDocument): Promise<boolean> {
    const lines = shown.getLines()
    const edited = lines.join('\n')
    snapshot.generation += 1
    await checkUnansweredText()
    const written = await sendText(edited, lines)
    if (written.ok) {
      snapshot.baseline = written.value
      snapshot.saved = edited
      snapshot.isWriteForced = false
      failure.value = null
      return true
    }
    if (written.error === 'notFound') isGone.value = true
    else failure.value = written.error
    return false
  }

  async function writeUnsavedText(): Promise<boolean> {
    isSaveWaiting = false
    if (!snapshot.shown || isGone.value || !snapshot.isDirty()) return false
    return writeOnce(snapshot.shown)
  }

  // The first await lets `save` hold the run before it can end. `running` is cleared with no await after the
  // last look at `isSaveWaiting`, so a save either finds the loop running and is done by it, or starts the next.
  async function runWrites(): Promise<void> {
    await Promise.resolve()
    try {
      while ((await writeUnsavedText()) && isSaveWaiting);
    } catch {
      failure.value = 'unreachable'
    }
    running = null
    if (isCheckWaiting) {
      isCheckWaiting = false
      await onIdleCheck()
    }
  }

  function save(): Promise<void> {
    pause.clear()
    isSaveWaiting = true
    running ??= runWrites()
    return running
  }

  return {
    /** Writes now what the editor holds and the file does not, and answers when that is done. */
    save,

    /** Writes after a pause in the edits. */
    schedule: pause.restart,

    /** Whether a run of writes is going; if it is, the check of the disk happens when it ends. */
    deferCheck(): boolean {
      if (running) isCheckWaiting = true
      return running !== null
    },
  }
}
