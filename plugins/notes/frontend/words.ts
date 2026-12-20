/** Texts of a note tab: the banner for a file that changed on disk, and the one that dismisses a notice. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  stale: 'Saving paused: the file changed on disk.',
  gone: 'Saving paused: the note was removed from the vault. Your text is kept.',
  keep: 'Keep my version',
  take: 'Use disk version',
  makeAgain: 'Recreate it',
  dismiss: 'Dismiss banner',
  editorPlaceholder: 'Write',
  editorName: 'Editor',
  editorKeys: 'Tab indents. Press Escape, then Tab, to leave the editor.',
}
