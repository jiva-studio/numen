/** Why writing or reading a note is impossible. */
export type NoteErrorCode =
  /** The file, or the body passed, is past the ceiling. */
  | 'tooLarge'
  /** The core would not take the body it was given. */
  | 'bodyUnwritable'
  /** The vault does not hold this path as a note. */
  | 'notANote'
  /** The file is not valid UTF-8. */
  | 'notText'
  /** The frontmatter is broken, and the note can be neither read nor written. */
  | 'unreadable'
  /** The vault could not be reached. */
  | 'unreachable'
  /** The vault is managed by another plugin and is not written here. */
  | 'readOnly'
  /** The note changed at every attempt to write it, or no conflict copy could be named. */
  | 'changed'

/** The codes a note keeps as its own. */
const NOTE_CODES: ReadonlySet<string> = new Set<NoteErrorCode>([
  'tooLarge',
  'bodyUnwritable',
  'notANote',
  'notText',
  'unreadable',
  'unreachable',
  'readOnly',
  'changed',
])

const NOTE_CODE_OF: Readonly<Record<string, NoteErrorCode>> = {
  notFound: 'unreadable',
  alreadyExists: 'unreadable',
  invalidName: 'unreadable',
}

/** The code of a note for a code a vault answered with, and unreadable for one it has no word for. */
export const convertErrorCode = (from: string): NoteErrorCode =>
  NOTE_CODE_OF[from] ?? (NOTE_CODES.has(from) ? (from as NoteErrorCode) : 'unreadable')
