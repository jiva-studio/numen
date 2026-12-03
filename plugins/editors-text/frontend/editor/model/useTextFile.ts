import { ref } from 'vue'
import {
  UnsavedBuffersError,
  type FileConflict,
  type FileFailure,
  type FileText,
} from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import { findLineBreak, joinLines, type LineBreak } from '../lib/lineBreak'

/** The text an editor shows: its lines, and the whole text with `\n` between them. */
export interface TextDocument {
  getLines(): readonly string[]
  getText(): string
  replace(text: string): void
}

/**
 * One text file of a tab: read once, then written whole after each edit, one write at a time, each over
 * the fingerprint the read or the write before answered. A write the file refuses as changed pauses
 * saving until the person keeps their text or takes the file's.
 */
export function useTextFile(path: string, files: TextFiles) {
  const conflict = ref<FileConflict>(null)
  const failure = ref<FileFailure | null>(null)
  let isOpen = false

  let shown: TextDocument | null = null
  // Stryker disable next-line StringLiteral: `open` reads the file's break before any editor is shown
  let lineBreak: LineBreak = '\n'
  let baseline: string | null = null
  // Stryker disable next-line StringLiteral: `open` reads the saved text before any editor is shown
  let saved = ''
  let onDisk: FileText | null = null
  let running: Promise<void> | null = null
  let isCheckWaiting = false
  let isWriteForced = false
  let diskGeneration = 0

  const toDocumentText = (text: string): string => text.replace(/\r\n?/g, '\n')

  // Stryker disable next-line ConditionalExpression: the text is asked about only once an editor is shown
  const isDirty = (): boolean => shown !== null && (isWriteForced || shown.getText() !== saved)

  const holdText = (text: string): TextDocument => {
    let held = text
    return {
      getLines: () => held.split('\n'),
      getText: () => held,
      replace: (next) => {
        held = toDocumentText(next)
      },
    }
  }

  const showFile = (file: FileText): void => {
    lineBreak = findLineBreak(file.text)
    baseline = file.at
    saved = toDocumentText(file.text)
    onDisk = null
    isWriteForced = false
    conflict.value = null
    failure.value = null
    shown?.replace(file.text)
  }

  async function settleChanged(): Promise<void> {
    const read = await files.readText(path)
    if (read.ok) {
      onDisk = read.value
      conflict.value = 'stale'
    } else if (read.error === 'notFound') {
      onDisk = null
      conflict.value = 'gone'
    } else {
      failure.value = read.error
    }
  }

  async function writeOnce(edited: TextDocument): Promise<boolean> {
    const lines = edited.getLines()
    diskGeneration += 1
    const written = await files.writeText(path, joinLines(lines, lineBreak), baseline)
    if (written.ok) {
      baseline = written.value
      saved = lines.join('\n')
      isWriteForced = false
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
      while (isWritten && shown && conflict.value === null && isDirty())
        isWritten = await writeOnce(shown)
    } catch {
      failure.value = 'unreachable'
    }
    running = null
    if (isCheckWaiting) {
      isCheckWaiting = false
      await checkDisk()
    }
  }

  /** Writes what the editor holds and the file does not, and answers when nothing is left to write. */
  function save(): Promise<void> {
    running ??= runWrites()
    return running
  }

  async function checkDisk(): Promise<void> {
    if (running) {
      isCheckWaiting = true
      return
    }
    if (conflict.value !== null || !isOpen) return
    // A read that answers after a later read or write has started holds an older state of the file.
    const generation = ++diskGeneration
    const read = await files.readText(path)
    if (generation !== diskGeneration) return
    if (!read.ok) {
      if (read.error === 'notFound') conflict.value = 'gone'
      return
    }
    if (read.value.at === baseline) return
    if (isDirty()) {
      onDisk = read.value
      conflict.value = 'stale'
    } else {
      showFile(read.value)
    }
  }

  async function keepMine(): Promise<void> {
    isWriteForced ||= conflict.value === 'gone'
    baseline = conflict.value === 'gone' ? null : (onDisk?.at ?? baseline)
    onDisk = null
    conflict.value = null
    failure.value = null
    await save()
  }

  async function takeFile(): Promise<void> {
    if (onDisk) {
      showFile(onDisk)
      return
    }
    const read = await files.readText(path)
    if (read.ok) showFile(read.value)
    else failure.value = read.error
  }

  return {
    conflict,
    failure,

    /** Reads the file and hands its text to `show`, which answers the editor that shows it. */
    open: async (show: (text: string) => TextDocument | null): Promise<void> => {
      const read = await files.readText(path)
      if (!read.ok) {
        failure.value = read.error
        return
      }
      lineBreak = findLineBreak(read.value.text)
      baseline = read.value.at
      saved = toDocumentText(read.value.text)
      shown = show(read.value.text)
      isOpen = shown !== null
    },

    /** Starts the write of an edit, unless saving is paused. */
    edit: (): void => {
      // Stryker disable next-line ConditionalExpression,LogicalOperator: a write loop writes nothing while saving is paused or before an editor is shown
      if (isOpen && conflict.value === null) save().catch(() => undefined)
    },

    /** A change of the vault names the file: shows the new text of a clean tab, or pauses saving. */
    checkDisk,
    keepMine,
    takeFile,

    /** The text the file holds unwritten, as the window and the closing of the tab see it. */
    buffer: {
      /**
       * Holds the text of an editor that goes away, writes it, and returns whether nothing is left
       * unwritten. Text that stays unwritten is kept for the flush of the window to ask about.
       */
      release: async (): Promise<boolean> => {
        // Stryker disable next-line LogicalOperator: the file is open exactly when an editor is shown
        if (!isOpen || !shown) return true
        shown = holdText(shown.getText())
        await save()
        return conflict.value === null && !isDirty()
      },

      /** Writes what is not written yet, and rejects with what stays unwritten. */
      flush: async (): Promise<void> => {
        // Stryker disable next-line ConditionalExpression: a write loop writes nothing before an editor is shown, and nothing is left unwritten then
        if (!isOpen) return
        await save()
        if (conflict.value === null && !isDirty()) return
        throw new UnsavedBuffersError([{ name: path, keep: keepMine, take: takeFile }])
      },
    },
  }
}
