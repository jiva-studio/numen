/**
 * Two vaults made up for the phone screen: one person's notebook of work and life, and a small family vault. Each
 * file has its prose, and the notes it is a child of, the children it has, and the notes it jumps to, which the plex
 * draws.
 */
import { createNote, type Entry } from './entries'
import { LIFE } from './notebookLife'
import { WORK } from './notebookWork'

export type { Entry } from './entries'

const FAMILY_ENTRIES: readonly Entry[] = [
  createNote('Family.md', ['# Family', '- [[Summer at the lake]]', '- [[Birthdays]]'], {
    children: ['Summer at the lake.md', 'Birthdays.md'],
  }),
  createNote(
    'Summer at the lake.md',
    [
      '# Summer at the lake',
      'The cabin from 2 to 16 August.',
      '- Ask [[Birthdays]] who comes when',
    ],
    { parents: ['Family.md'], jumps: ['Birthdays.md'] },
  ),
  createNote('Birthdays.md', ['# Birthdays', '- Mum, 4 March', '- Leo, 19 August'], {
    parents: ['Family.md'],
  }),
]

/** A made-up vault, the note it opens with, and its files. */
export interface StoryVault {
  readonly id: string
  readonly name: string
  readonly home: string
  readonly entries: readonly Entry[]
}

const NOTEBOOK: StoryVault = {
  id: 'notebook',
  name: 'Notebook',
  home: 'Home.md',
  entries: [...WORK, ...LIFE],
}
const FAMILY: StoryVault = {
  id: 'family',
  name: 'Family',
  home: 'Family.md',
  entries: FAMILY_ENTRIES,
}

/** The vaults of the phone, the first open. */
export const VAULTS: readonly StoryVault[] = [NOTEBOOK, FAMILY]

/** The files of the notebook opened lately, as the phone keeps them, newest first. */
export const RECENT = {
  'numen.recent.notebook': JSON.stringify([
    'Reading/The Design of Everyday Things.md',
    'Projects/Atlas.md',
    'Meetings/Atlas weekly 12 Jan.md',
    'Travel/alfama.jpg',
  ]),
}

/** A vault in Numen Sync that is not on the phone. */
export const ARCHIVE = { remoteId: 'archive', name: 'Archive' } as const

/** A phone whose one vault was just made and holds nothing yet. */
export const EMPTY_VAULTS: readonly StoryVault[] = [
  { id: 'new-notebook', name: 'Notebook', home: '', entries: [] },
]
