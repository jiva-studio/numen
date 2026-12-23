import type { NoteRef } from '@numen/plugin-sdk'

/** Keeps the first note of each path, in the order of the list. */
export const removeDuplicateNotes = (notes: readonly NoteRef[]): NoteRef[] => {
  const paths = new Set<string>()
  return notes.filter(({ path }) => {
    if (paths.has(path)) return false
    paths.add(path)
    return true
  })
}
