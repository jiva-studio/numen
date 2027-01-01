import { onBeforeUnmount } from 'vue'
import { asFailure } from '@numen/result'
import type { NoteApi } from '@/entities/note'
import { t } from '@/shared/lib/t'

type NoteText = Pick<NoteApi, 'readNote' | 'writeNote' | 'openNote'>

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
    ...(notes.openNote && { openNote: notes.openNote }),
    readNote: async (path) => (isMounted ? notes.readNote(path) : asFailure(t('note.vaultClosed'))),
    writeNote: async (path, prose, baseline) =>
      isMounted ? notes.writeNote(path, prose, baseline) : asFailure(t('note.vaultClosed')),
  }
}
