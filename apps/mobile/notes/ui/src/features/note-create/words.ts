/** The words of making a note from a search. */
export const WORDS = {
  createNote: 'Create note',
  newNote: 'New note',
  asParent: 'Parent',
  asChild: 'Child',
  asJump: 'Jump',
  notCreated: 'Note not created',
} as const

/** The notice of a note that was not made: its title and why. */
export function formatNotCreated(title: string, reason: string): string {
  return `${WORDS.notCreated} “${title}”: ${reason}`
}
