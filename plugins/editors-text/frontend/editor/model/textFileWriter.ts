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

/**
 * Sends a text over the fingerprint of the snapshot, and answers null where the person gave the text up
 * before the vault answered. After a write with no answer it first reads whether the file has that text.
 */
function createTextSender({
  path,
  files,
  snapshot,
}: Pick<TextFileWriterOptions, 'path' | 'files' | 'snapshot'>) {
  async function checkUnansweredText(): Promise<void> {
    if (snapshot.unanswered === null) return
    const read = await files.readText(path)
    snapshot.settleUnanswered(read.ok ? read.value : null)
  }

  return async (edited: string, lines: readonly string[]) => {
    const generation = ++snapshot.generation
    const isGivenUp = (): boolean => generation !== snapshot.generation
    let isSent = false
    try {
      await checkUnansweredText()
      if (isGivenUp()) return null
      isSent = true
      const text = joinLines(lines, snapshot.lineBreak)
      const written = await files.writeText(path, text, snapshot.baseline)
      return isGivenUp() ? null : written
    } catch (error) {
      if (isGivenUp()) return null
      if (isSent) snapshot.unanswered = edited
      throw error
    }
  }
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
  const { snapshot, isGone, failure, onIdleCheck } = options
  const sendText = createTextSender(options)
  let running: Promise<void> | null = null
  let isSaveWaiting = false
  let isCheckWaiting = false
  /** Counts the runs given up, so a write that answers late ends none of the runs after it. */
  let runCount = 0
  let endRun: () => void = () => undefined
  const pause = createPause(() => {
    save().catch(() => undefined)
  })

  /** Writes the text once, and answers whether an edit that waits is written next. */
  async function writeOnce(shown: TextDocument): Promise<boolean> {
    const lines = shown.getLines()
    const edited = lines.join('\n')
    const written = await sendText(edited, lines)
    if (written === null) return false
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
    const run = runCount
    await Promise.resolve()
    try {
      while ((await writeUnsavedText()) && isSaveWaiting);
    } catch {
      failure.value = 'unreachable'
    }
    if (run !== runCount) return
    running = null
    if (isCheckWaiting) {
      isCheckWaiting = false
      await onIdleCheck()
    }
  }

  function save(): Promise<void> {
    pause.clear()
    isSaveWaiting = true
    if (running) return running
    const givenUp = new Promise<void>((resolve) => {
      endRun = resolve
    })
    running = Promise.race([runWrites(), givenUp])
    return running
  }

  return {
    /** Writes now what the editor holds and the file does not, and answers when that is done. */
    save,

    /** Gives up the writes that wait and the run under way, which may get no answer. */
    cancel(): void {
      pause.clear()
      runCount += 1
      endRun()
      running = null
      isSaveWaiting = false
      isCheckWaiting = false
    },

    /** Writes after a pause in the edits. */
    schedule: pause.restart,

    /** Whether a run of writes is going; if it is, the check of the disk happens when it ends. */
    deferCheck(): boolean {
      if (running) isCheckWaiting = true
      return running !== null
    },
  }
}
