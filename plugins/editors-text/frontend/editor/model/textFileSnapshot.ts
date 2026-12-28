import type { FileText } from '@numen/plugin-sdk'
import { findLineBreak, type LineBreak } from '../lib/lineBreak'

/** The text an editor shows: its lines, and the whole text with `\n` between them. */
export interface TextDocument {
  getLines(): readonly string[]
  getText(): string
  /** Whether the keyboard composes a word, which a change of the text would cut. */
  isComposing(): boolean
  replace(text: string): void
}

const toDocumentText = (text: string): string => text.replace(/\r\n?/g, '\n')

function holdText(text: string): TextDocument {
  let held = text
  return {
    getLines: () => held.split('\n'),
    getText: () => held,
    isComposing: () => false,
    replace: (next) => {
      held = toDocumentText(next)
    },
  }
}

/**
 * What the editor shows of one file against what the disk held when it was last read or written: the line
 * break the file uses, the fingerprint a write is made over, the text that was saved, and the text of a
 * write that got no answer, so it is not known whether the file has it.
 */
export function createTextFileSnapshot() {
  const snapshot = {
    shown: null as TextDocument | null,
    lineBreak: '\n' as LineBreak,
    baseline: null as string | null,
    saved: '',
    unanswered: null as string | null,
    isWriteForced: false,
    /** Counts the reads and writes begun, so a read that answers after a later one is known as older. */
    generation: 0,

    isDirty(): boolean {
      const { shown } = snapshot
      if (shown === null) return false
      return (
        snapshot.isWriteForced || snapshot.unanswered !== null || shown.getText() !== snapshot.saved
      )
    },

    /** Takes the line break, the fingerprint and the text of a file the disk answered. */
    read(file: FileText): void {
      snapshot.lineBreak = findLineBreak(file.text)
      snapshot.baseline = file.at
      snapshot.saved = toDocumentText(file.text)
    },

    /** Shows the file in the editor, forgetting what was held against it. */
    show(file: FileText): void {
      snapshot.read(file)
      snapshot.unanswered = null
      snapshot.isWriteForced = false
      snapshot.shown?.replace(file.text)
    },

    /** Gives up the unsaved text: the editor shows the text last saved. A write under way is outdated. */
    revert(): void {
      snapshot.generation += 1
      snapshot.unanswered = null
      snapshot.isWriteForced = false
      if (snapshot.isDirty()) snapshot.shown?.replace(snapshot.saved)
    },

    /** The person makes the file again: its text is written even if it did not change, over no fingerprint. */
    recreate(): void {
      snapshot.isWriteForced = true
      snapshot.baseline = null
    },

    /** The file was read after a write that got no answer: if it has the text of that write, the write was done. */
    settleUnanswered(found: FileText | null): void {
      const { unanswered } = snapshot
      snapshot.unanswered = null
      if (!found || unanswered === null || toDocumentText(found.text) !== unanswered) return
      snapshot.baseline = found.at
      snapshot.saved = unanswered
    },

    /** Keeps the text of an editor that goes away, so it is written without the editor. */
    hold(): void {
      if (snapshot.shown) snapshot.shown = holdText(snapshot.shown.getText())
    },
  }
  return snapshot
}

export type TextFileSnapshot = ReturnType<typeof createTextFileSnapshot>
