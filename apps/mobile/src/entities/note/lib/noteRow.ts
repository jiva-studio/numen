/** A note of the vault as the list shows it: its title, and the folder it is in, empty for the root. */
export interface NoteRow {
  readonly path: string
  readonly title: string
  readonly folder: string
}

const NOTE_EXTENSION = '.md'

/** The row of the note at `path`. */
export function createNoteRow(path: string): NoteRow {
  const slash = path.lastIndexOf('/')
  const name = path.slice(slash + 1)
  return {
    path,
    title: name.endsWith(NOTE_EXTENSION) ? name.slice(0, -NOTE_EXTENSION.length) : name,
    folder: slash < 0 ? '' : path.slice(0, slash),
  }
}

/** Orders rows by title, and rows of one title by path. */
export const compareNoteRows = (first: NoteRow, second: NoteRow): number =>
  first.title.localeCompare(second.title) || first.path.localeCompare(second.path)
