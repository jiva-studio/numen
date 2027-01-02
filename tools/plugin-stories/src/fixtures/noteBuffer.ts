import { shallowReactive } from 'vue'
import type { NoteBuffer } from '@numen/plugin-host'

/** The note views in the Storybook session read their current text by path. */
export function createNoteBuffer(notes: Map<string, string>): NoteBuffer {
  const paths = new Map<string, string>()
  const bodies = shallowReactive(notes)
  const ignore = () => undefined
  const open = (id: string, path: string) => {
    paths.set(id, path)
  }
  return {
    open,
    reload: open,
    close: (id) => Promise.resolve(paths.delete(id)),
    discard: (id) => {
      paths.delete(id)
    },
    setBody: (id, body) => {
      const path = paths.get(id)
      if (path) bodies.set(path, body)
    },
    save: ignore,
    keep: ignore,
    take: ignore,
    hasUnsavedText: () => false,
    flushPending: () => Promise.resolve(),
    getOpenNote: (id) => {
      const path = paths.get(id) ?? ''
      return { path, body: bodies.get(path) ?? '', state: 'clean' }
    },
    getErrorMessage: () => '',
  }
}
