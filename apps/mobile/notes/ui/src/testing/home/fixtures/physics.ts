/**
 * The vault of physics notes the window stories show, on the phone: the same texts, with the notes each one is joined
 * to. An agent of its own adds a line to the note on entropy.
 */
import { asFailure, asValue } from '@numen/result'
import type { NoteApi } from '@/entities/note'
import type { Agent } from '@/features/agent-chat'
import { NOTES } from '../../../../../../../../libs/plugin/sdk-ts/stories/.storybook/frame/vault'
import { createFile, createNote, type Entry } from './entries'
import type { StoryVault } from './vaults'

type Links = Parameters<typeof createNote>[2]

/** The note the sentence is about. */
const ENTROPY = 'Physics/Entropy.md'

/** What the person says to the phone, and the line the agent writes for it. */
export const COIN_REQUEST = 'Add to my entropy note that a fair coin has one bit'
const COIN_LINE = '- A fair coin has one bit'

/** The line of the note the new one stands under. */
const LAST_LINE = '- Landauer, 1961 — what clearing one bit costs'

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
  name: 'Physics',
  home: ENTROPY,
  entries: ENTRIES,
}

/** An agent that does the one thing asked of it: writes the line about the coin into the note on entropy. */
export const createCoinAgent = (notes: NoteApi): Agent => ({
  ask: async (_question, show) => {
    show({ step: 'note edit Entropy', text: '', isRunning: true })
    const read = await notes.readNote(ENTROPY)
    if (!read.ok) return asFailure(read.error)
    const prose = read.value.prose.replace(LAST_LINE, `${LAST_LINE}\n${COIN_LINE}`)
    const written = await notes.writeNote(ENTROPY, prose, null)
    if (!written.ok) return asFailure(written.error)
    return asValue({
      text: 'Added “A fair coin has one bit” to your note Entropy, under Where the two meet.',
      action: 'note edit Entropy',
      path: ENTROPY,
      run: 'run-coin',
    })
  },
  listModels: () =>
    Promise.resolve(
      asValue([{ connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }]),
    ),
  undo: () => Promise.resolve(asValue({ undone: [ENTROPY], kept: [] })),
})
