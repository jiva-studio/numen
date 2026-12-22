/**
 * The vault of physics notes the window stories show, on the phone: the same texts, with the notes each one is joined
 * to. An agent of its own adds a note below the one on entropy.
 */
import { asFailure, asValue } from '@numen/result'
import type { NoteApi } from '@/entities/note'
import type { Agent } from '@/features/agent-chat'
import { NOTES } from '../../../../../../../../libs/plugin/sdk-ts/stories/.storybook/frame/vault'
import { createFile, createNote, type Entry } from './entries'
import type { StoryVault } from './vaults'

type Links = Parameters<typeof createNote>[2]

/** The note the vault opens at. */
const ENTROPY = 'Physics/Entropy.md'

/** What the person says to the phone, and the note the agent makes for it. */
export const NOTE_REQUEST = 'Add a note on black holes under Entropy'
const NEW_NOTE = 'Black holes'

/** The phone draws no emphasis inside a line and no quote, so its texts are written without the marks. */
const createVaultNote = (path: keyof typeof NOTES, links: Links = {}): Entry =>
  createNote(
    path,
    [`# ${path.slice(path.lastIndexOf('/') + 1, -3)}`, NOTES[path].replaceAll(/\*|^> /gmu, '')],
    links,
  )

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
  createVaultNote(ENTROPY, {
    tags: ['core'],
    parents: PARENTS,
    children: ['Physics/The second law.md', 'Physics/Free energy.md', 'Physics/Heat death.md'],
    jumps: [
      "Physics/Maxwell's demon.md",
      'Computation/Shannon entropy.md',
      "Computation/Landauer's principle.md",
    ],
  }),
  createVaultNote('Physics/The second law.md', { tags: ['law'] }),
  createVaultNote('Physics/Free energy.md', { tags: ['energy'] }),
  createVaultNote('Physics/Heat death.md'),
  createVaultNote('Physics/Entropy of mixing.md'),
  createVaultNote("Physics/Maxwell's demon.md", { tags: ['thought experiment'] }),
  createVaultNote("Physics/Szilard's engine.md"),
  createVaultNote('Computation/Shannon entropy.md', { tags: ['information'] }),
  createVaultNote("Computation/Landauer's principle.md", { tags: ['information'] }),
  createFile('Reading/Boltzmann 1877.pdf', 'document'),
  createFile('Reading/Shannon 1948.pdf', 'document'),
  createVaultNote('Inbox.md'),
  createVaultNote('Reading list.md'),
]

/** The physics vault, open at the note on entropy. */
export const PHYSICS: StoryVault = {
  id: 'physics',
  name: '🪐 Physics',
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
      action: `note create ${NEW_NOTE}`,
      path: created.value,
      run: 'run-note',
    })
  },
  listModels: () =>
    Promise.resolve(
      asValue([{ connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }]),
    ),
  undo: () => Promise.resolve(asValue({ undone: [`${NEW_NOTE}.md`], kept: [] })),
})
