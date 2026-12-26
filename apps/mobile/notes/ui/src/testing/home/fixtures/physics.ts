/**
 * The vault of physics notes the window stories show, on the phone: the same texts, with the notes each one is joined
 * to. An agent of its own adds a note below the one on entropy.
 */
import { asFailure, asValue } from '@numen/result'
import type { NoteApi } from '@/entities/note'
import type { Agent } from '@/features/agent-chat'
import { createFile, createNote, type Entry } from './entries'
import type { StoryVault } from './vaults'

type Links = Parameters<typeof createNote>[2]

/** The note the vault opens at. */
const ENTROPY = 'Physics/Entropy.md'

/** What the person says to the phone, and the note the agent makes for it. */
export const NOTE_REQUEST = 'Add a note on black holes under Entropy'
const NEW_NOTE = 'Black holes'

const ENTROPY_TEXT = `How many arrangements a state could have been made of, counted the same way in a gas and in a message. Boltzmann counted the microstates a temperature leaves open; Shannon counted the messages a channel could have sent.

## Where the two meet

A demon that sorts fast molecules from slow ones appears to lower the entropy of the gas for nothing. It does not: sorting means knowing which molecule is which, and the knowing is paid for when the memory holding it is cleared.

- Boltzmann, 1877 — Über die Beziehung, p. 373
- Shannon, 1948 — the same logarithm, in bits
- Landauer, 1961 — what clearing one bit costs

## What is still open

Whether Free energy belongs under this note or beside it.`

const createVaultNote = (path: string, text: string, links: Links = {}): Entry =>
  createNote(path, [`# ${path.slice(path.lastIndexOf('/') + 1, -3)}`, text], links)

const PARENTS = ['Physics/Thermodynamics.md', 'Computation/Information theory.md']

const ENTRIES: readonly Entry[] = [
  createNote('Physics/Thermodynamics.md', [
    '# Thermodynamics',
    'Heat, work, and what limits turning one into the other.',
  ]),
  createNote('Computation/Information theory.md', [
    '# Information theory',
    'How much a message can say, and how much of it survives a noisy channel.',
  ]),
  createVaultNote(ENTROPY, ENTROPY_TEXT, {
    tags: ['core'],
    parents: PARENTS,
    children: ['Physics/The second law.md', 'Physics/Free energy.md', 'Physics/Heat death.md'],
    jumps: [
      "Physics/Maxwell's demon.md",
      'Computation/Shannon entropy.md',
      "Computation/Landauer's principle.md",
    ],
  }),
  createVaultNote('Physics/The second law.md', 'Entropy never falls in a closed system.', {
    tags: ['law'],
  }),
  createVaultNote(
    'Physics/Free energy.md',
    'The work a system can give at a constant temperature.',
    { tags: ['energy'] },
  ),
  createVaultNote('Physics/Heat death.md', 'The state in which no difference is left to do work.'),
  createVaultNote(
    'Physics/Entropy of mixing.md',
    'Two gases mix by themselves and do not separate again.',
  ),
  createVaultNote(
    "Physics/Maxwell's demon.md",
    'A being at a door sorts fast molecules from slow ones.',
    { tags: ['thought experiment'] },
  ),
  createVaultNote(
    "Physics/Szilard's engine.md",
    'One molecule, one bit, and the work between them.',
  ),
  createVaultNote(
    'Computation/Shannon entropy.md',
    'The average number of yes-or-no questions a message leaves open.',
    { tags: ['information'] },
  ),
  createVaultNote(
    "Computation/Landauer's principle.md",
    'Clearing one bit of memory costs at least kT ln 2 of heat.',
    { tags: ['information'] },
  ),
  createFile('Reading/Boltzmann 1877.pdf', 'document'),
  createFile('Reading/Shannon 1948.pdf', 'document'),
  createVaultNote('Inbox.md', 'Ask about the exam date.'),
  createVaultNote('Reading list.md', 'Boltzmann 1877, then Shannon 1948.'),
]

/** The physics vault, open at the note on entropy. */
export const PHYSICS: StoryVault = {
  id: 'physics',
  name: '🔥 Physics',
  home: ENTROPY,
  entries: ENTRIES,
}

/** An agent that does the one thing asked of it: adds the note as a child of the note on entropy. */
export const createNoteAgent = (notes: NoteApi): Agent => ({
  ask: async (_question, show) => {
    show({ step: `note create ${NEW_NOTE}`, text: '', isRunning: true })
    const created = await notes.createRelatedNote(ENTROPY, 'child', NEW_NOTE)
    if (!created.ok) return asFailure(created.error)
    return asValue({
      text: `Added “${NEW_NOTE}” under Entropy.`,
      changes: [{ path: created.value }],
      run: 'run-note',
    })
  },
  listModels: () =>
    Promise.resolve(
      asValue([{ connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }]),
    ),
  undo: () => Promise.resolve(asValue({ undone: [`${NEW_NOTE}.md`], kept: [] })),
  readRunReplies: () => Promise.resolve(new Map()),
})
