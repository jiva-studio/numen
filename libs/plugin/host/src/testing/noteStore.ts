import type { NoteBuffer } from '../tab-kinds'

/** The window's store of open notes, reduced to what a view reads, recording the ids it opens and closes. */
export type NoteStore = NoteBuffer & { readonly opened: string[]; readonly closed: string[] }

export function createNoteStore(): NoteStore {
  const paths = new Map<string, string>()
  const opened: string[] = []
  const closed: string[] = []
  const ignore = () => undefined
  return {
    opened,
    closed,
    open: (id, path) => {
      opened.push(id)
      paths.set(id, path)
    },
    reload: ignore,
    close: (id) => {
      closed.push(id)
      return Promise.resolve(paths.delete(id))
    },
    discard: (id) => {
      paths.delete(id)
    },
    setBody: ignore,
    save: ignore,
    keep: ignore,
    take: ignore,
    hasUnsavedText: () => false,
    flushPending: () => Promise.resolve(),
    getOpenNote: (id) => {
      const path = paths.get(id) ?? ''
      return { path, body: path ? `Body of ${path}` : '', state: 'clean' }
    },
    getErrorMessage: () => '',
  }
}
