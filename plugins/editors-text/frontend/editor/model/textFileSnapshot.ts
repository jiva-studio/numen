import type { FileText } from '@numen/plugin-sdk'
import { findLineBreak, type LineBreak } from '../lib/lineBreak'

/** The text an editor shows: its lines, and the whole text with `\n` between them. */
export interface TextDocument {
  getLines(): readonly string[]
  getText(): string
  replace(text: string): void
}

const toDocumentText = (text: string): string => text.replace(/\r\n?/g, '\n')

function holdText(text: string): TextDocument {
  let held = text
  return {
    getLines: () => held.split('\n'),
    getText: () => held,
    replace: (next) => {
      held = toDocumentText(next)
    },
  }
}

/**
 * What the editor shows of one file against what the disk held when it was last read or written: the line
 * break the file uses, the fingerprint a write is made over, the text that was saved, and the file as the
 * disk holds it when it changed under the person.
 */
export function createTextFileSnapshot() {
  const snapshot = {
    shown: null as TextDocument | null,
    lineBreak: '\n' as LineBreak,
    baseline: null as string | null,
    saved: '',
    onDisk: null as FileText | null,
    isWriteForced: false,
    /** Counts the reads and writes begun, so a read that answers after a later one is known as older. */
    generation: 0,

    isDirty(): boolean {
      const { shown } = snapshot
      return shown !== null && (snapshot.isWriteForced || shown.getText() !== snapshot.saved)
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
      snapshot.onDisk = null
      snapshot.isWriteForced = false
      snapshot.shown?.replace(file.text)
    },

    /** The person keeps their text over the file: it is written even if it did not change, over the fingerprint of the file that is there, or over none where the file is gone. */
    keepMine(isGone: boolean): void {
      snapshot.isWriteForced ||= isGone
      snapshot.baseline = isGone ? null : (snapshot.onDisk?.at ?? snapshot.baseline)
      snapshot.onDisk = null
    },

    /** Keeps the text of an editor that goes away, so it is written without the editor. */
    hold(): void {
      if (snapshot.shown) snapshot.shown = holdText(snapshot.shown.getText())
    },
  }
  return snapshot
}

export type TextFileSnapshot = ReturnType<typeof createTextFileSnapshot>
