import type { FileFailure } from '@numen/plugin-sdk'

/** Texts of a Text Editor tab. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  title: 'Text Editor',
  gone: 'Saving paused: the file was removed from the vault. Your text is kept.',
  makeAgain: 'Recreate it',
  take: 'Use disk version',
}

/** Why a text file was not opened or not saved. A file is `missing` where there was none when its tab opened. */
export type TextFileFailure = Exclude<FileFailure, 'notFound'> | 'missing'

export const FAILURE_WORDS: Record<TextFileFailure, string> = {
  missing: 'The file is not in the vault.',
  notANote: 'This file cannot be opened as text.',
  notText: 'This file is not a text file.',
  tooLarge: 'This file is too large for the editor.',
  bodyUnwritable: 'The text was not saved.',
  unreadable: 'The file could not be read.',
  alreadyExists: 'The text was not saved: a file is in the way of its folder.',
  invalidName: 'The text was not saved: the name of the file is not allowed.',
  unreachable: 'Numen is not responding; the text was not saved.',
  readOnly: 'This vault is read only; the text was not saved.',
  changed: 'Saving paused: the file changed on disk.',
}
