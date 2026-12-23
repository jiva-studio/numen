import { onBeforeUnmount } from 'vue'
import { asFailure } from '@numen/result'
import type { NoteApi } from '@/entities/note'

type NoteText = Pick<NoteApi, 'readNote' | 'writeNote'>

const UNMOUNTED_ERROR = 'The vault of the note is no longer open.'

/**
 * The reads and writes of `notes` while the screen of the vault is mounted. After that each call fails without
 * reaching the core, which can show another vault by then, so a save under way does not write there.
 */
export function useMountedNotes(notes: NoteText): NoteText {
  let isMounted = true
  onBeforeUnmount(() => {
    isMounted = false
  })
  return {
    readNote: async (path) => (isMounted ? notes.readNote(path) : asFailure(UNMOUNTED_ERROR)),
    writeNote: async (path, prose, baseline) =>
      isMounted ? notes.writeNote(path, prose, baseline) : asFailure(UNMOUNTED_ERROR),
  }
}
