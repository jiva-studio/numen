import { ref } from 'vue'
import { mergeText } from '../lib/mergeText'
import type { NoteBaseline, NoteRead, NoteStamp } from '../lib/note'

/**
 * The text of a note being edited beside the text the core last gave or took. A text read again is merged into the
 * edits, and the next write is made against it.
 */
export function createEditedText() {
  const prose = ref('')
  let coreProse = ''
  let baseline: NoteBaseline | null = null

  const hasEdits = (): boolean => prose.value !== coreProse

  return {
    prose,
    hasEdits,
    getBaseline: (): NoteBaseline | null => baseline,
    isChanged: (read: NoteRead): boolean => read.prose !== coreProse,
    applyRead: (read: NoteRead): void => {
      prose.value = hasEdits() ? mergeText(coreProse, prose.value, read.prose) : read.prose
      coreProse = read.prose
      baseline = read.stamp ? { prose: read.prose, stamp: read.stamp } : null
    },
    applyWrite: (written: string, writtenStamp: NoteStamp | null): void => {
      coreProse = written
      const stamp = writtenStamp ?? baseline?.stamp
      baseline = stamp ? { prose: written, stamp } : null
    },
  }
}
