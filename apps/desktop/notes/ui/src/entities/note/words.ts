/** Texts of a note tab: the file conflict messages and the two resolution actions. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  stale: 'Saving paused: the file changed on disk.',
  gone: 'Saving paused: the note was removed from the vault. Your text is kept.',
  makeAgain: 'recreate it',
  keep: 'Keep my version',
  take: 'Use disk version',
}
