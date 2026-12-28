/** Note tab text shown when its file blocks it. */
// Stryker disable StringLiteral: interface copy that code never compares
import type { NoteErrorCode } from './errorCode'

export const ERROR_MESSAGES: Record<NoteErrorCode, string> = {
  notANote: 'not a note',
  notText: 'not a text file',
  tooLarge: 'note too large for the editor',
  bodyUnwritable: 'text cannot start with frontmatter',
  unreadable: 'frontmatter unreadable',
  unreachable: 'vault unreachable, note not saved',
  readOnly: 'This vault is read only',
  changed: 'not saved: the note changed on disk',
}
