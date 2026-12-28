import type { flattenOpenNotes } from '@/entities/note'
import type { Conflict, FlushHandler } from './flush'

/** What the flush needs of the notes of a window. */
type FlushedNotes = Pick<
  ReturnType<typeof flattenOpenNotes>,
  'flush' | 'getUnsavedTabs' | 'keep' | 'take'
>

/**
 * Writes the open notes at quit. A note whose text could still not be written is a conflict: the
 * person keeps it, which writes it again (as the file again, when the file was deleted), or takes
 * the file's version, which drops the text. A deleted file's version is the text it last had.
 */
export function createNoteFlushHandler(notes: FlushedNotes): FlushHandler {
  return async () => {
    await notes.flush()
    return notes.getUnsavedTabs().map((note): Conflict => ({
      note,
      // The run of the handlers that follows waits for this write.
      keep: () => Promise.resolve(notes.keep(note)),
      take: () => Promise.resolve(notes.take(note)),
    }))
  }
}
