import { ref } from 'vue'
import type { NoteBaseline, NoteRead, NoteStamp } from '../lib/note'

const endLine = (text: string): string => (text === '' || text.endsWith('\n') ? text : `${text}\n`)

const isSameText = (one: string, other: string): boolean => endLine(one) === endLine(other)

/**
 * The text of a note being edited beside the text the core last gave or took. The next write is made against the
 * latter, which stays while there are edits, so the core sees that the note changed elsewhere. A text sent with no
 * answer is an edit until it is known whether the core took it.
 */
export function createEditedText() {
  const prose = ref('')
  let coreProse = ''
  let coreStamp: NoteStamp | null = null
  let unansweredText: string | null = null

  const hasEdits = (): boolean => unansweredText !== null || prose.value !== coreProse

  function setCoreText(text: string, stamp: NoteStamp | null): void {
    coreProse = text
    coreStamp = stamp
  }

  return {
    prose,
    hasEdits,
    hasUnansweredText: (): boolean => unansweredText !== null,
    getBaseline: (): NoteBaseline => ({ prose: coreProse, stamp: coreStamp }),
    replace: (read: NoteRead) => {
      unansweredText = null
      setCoreText(read.prose, read.stamp)
      prose.value = read.prose
    },
    isChanged: (read: NoteRead): boolean => !isSameText(read.prose, coreProse),
    /**
     * Shows a text read again, unless there are edits. The text shown stays when only the line break the core ends a
     * text with is new.
     */
    applyRead: (read: NoteRead): void => {
      if (hasEdits()) return
      if (!isSameText(read.prose, prose.value)) prose.value = read.prose
      setCoreText(prose.value, read.stamp)
    },
    /**
     * Starts a write of the text. The function returned takes the answer: the file written, null for a write that names
     * none, undefined for an error.
     */
    startWrite: (written: string) => {
      unansweredText = written
      return (stamp: NoteStamp | null | undefined): void => {
        unansweredText = null
        if (stamp !== undefined) setCoreText(written, stamp ?? coreStamp)
      }
    },
    /** Counts the text sent with no answer as written when it is the text read. */
    applyReadAfterWrite: (read: NoteRead): void => {
      if (unansweredText !== null && isSameText(read.prose, unansweredText))
        setCoreText(read.prose, read.stamp)
    },
  }
}
