/** The words of making a note from a search. */
export const WORDS = {
  createNote: 'Create note',
  newNote: 'New note',
  asParent: 'Parent',
  asChild: 'Child',
  asJump: 'Jump',
  notCreated: (title: string): string => `Note “${title}” not created`,
} as const
