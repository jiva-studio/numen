/**
 * The vault of physics notes the window stories show, on the phone: the same texts, with the notes each one is joined
 * to. An agent of its own adds a book to the reading list.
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

/** The note the agent writes the book into. */
const READING_LIST = 'Reading list.md'

/** What the person says to the phone, and the line the agent writes for it. */
export const BOOK_REQUEST = 'Add On Heat and Order to my reading list'
const BOOK_LINE = '- On Heat and Order'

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
  createVaultNote(READING_LIST),
]

/** The physics vault, open at the note on entropy. */
export const PHYSICS: StoryVault = {
  id: 'physics',
  name: 'Physics',
  home: ENTROPY,
  entries: ENTRIES,
}

/** An agent that does the one thing asked of it: writes the book into the reading list. */
export const createReadingAgent = (notes: NoteApi): Agent => ({
  ask: async (_question, show) => {
    show({ step: 'note edit Reading list', text: '', isRunning: true })
    const read = await notes.readNote(READING_LIST)
    if (!read.ok) return asFailure(read.error)
    const prose = `${read.value.prose.trimEnd()}\n${BOOK_LINE}\n`
    const written = await notes.writeNote(READING_LIST, prose, null)
    if (!written.ok) return asFailure(written.error)
    return asValue({
      text: 'Added “On Heat and Order” to your Reading list.',
      action: 'note edit Reading list',
      path: READING_LIST,
      run: 'run-book',
    })
  },
  listModels: () =>
    Promise.resolve(
      asValue([{ connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }]),
    ),
  undo: () => Promise.resolve(asValue({ undone: [READING_LIST], kept: [] })),
})
