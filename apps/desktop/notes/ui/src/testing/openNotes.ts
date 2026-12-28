/**
 * The open notes of a window over the note calls a test answers, saved by the code that saves them
 * in the window. A change of the vault and a quit reach them as they do there.
 */
import { flattenOpenNotes, useOpenNotes, type NoteBufferApi } from '@/entities/note'
import { createOpenBuffers } from '@/shared/model/buffer'

export type TestNotesOptions = Parameters<typeof useOpenNotes>[2]

export function openTestNotes(api: NoteBufferApi, how?: TestNotesOptions) {
  const buffers = createOpenBuffers()
  return {
    ...flattenOpenNotes(useOpenNotes(api, buffers, how)),
    buffers,
    applyPathChanges: buffers.applyPathChanges,
    flush: buffers.flush,
    /** The tabs whose text could not be written. */
    getUnsavedTabs: (): readonly string[] => buffers.getUnsaved().map((one) => one.name),
  }
}
