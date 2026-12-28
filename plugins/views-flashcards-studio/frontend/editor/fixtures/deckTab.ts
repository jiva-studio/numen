/** An invented deck of Sanskrit roots, as the deck tab is given it. */
import { fn } from 'storybook/test'
import { computed } from 'vue'
import { createMarks, type Marks } from '../../lib/marks'
import type { DeckTabState } from '../../lib/tabs'

const NO_MARKS: Marks = createMarks([], [], [])

const WORD = { name: 'Word', fields: ['Word', 'Reading', 'Meaning', 'In a sentence'] }
const ROOT_CUT = { name: 'Root', fields: ['Root', 'Class', 'Present', 'Meaning'] }

const card = (
  id: string,
  section: string,
  cardModelLink: string,
  values: readonly { field: string; text: string }[],
) => ({ id, section, cardModel: cardModelLink, filled: values })

const root = (
  id: string,
  section: string,
  [klass, present, meaning]: readonly [string, string, string],
) =>
  card(id, section, 'Root', [
    { field: 'Root', text: id },
    { field: 'Class', text: klass },
    { field: 'Present', text: present },
    { field: 'Meaning', text: meaning },
  ])

const CARDS = [
  root('gam', 'going', ['1, thematic', 'gacchati', 'to go, to move']),
  root('car', 'going', ['1', 'carati', 'to walk, to wander']),
  root('sthā', 'going', ['1', 'tiṣṭhati', 'to stand, to stay']),
  root('i', 'going', ['2', 'eti', 'to go']),
  root('vid', 'knowing', ['2', 'vetti', 'to know']),
  root('jñā', 'knowing', ['9', 'jānāti', 'to know, to recognise']),
  root('smṛ', 'knowing', ['1', 'smarati', 'to remember']),
  card('mārga', 'nouns', 'Word', [
    { field: 'Word', text: 'mārga' },
    { field: 'Reading', text: 'मार्ग' },
    { field: 'Meaning', text: 'a road, a way' },
    { field: 'In a sentence', text: 'sa mārgaṃ gacchati' },
  ]),
]

const SECTIONS = [
  { id: 'going', name: 'Verbs of going' },
  { id: 'knowing', name: 'Verbs of knowing' },
  { id: 'nouns', name: 'Nouns off them' },
]

export const DECK_STATE: DeckTabState = {
  id: 'Sanskrit/Roots.md',
  data: {
    buffer: computed(() => ({
      path: 'Sanskrit/Roots.md',
      status: 'clean',
      error: null,
      hasUnsavedText: false,
    })),
    isRead: computed(() => true),
    title: computed(() => 'Roots'),
    deck: computed(() => ({ preamble: '', cards: [], sections: [], tail: '' })),
    deckCards: computed(() => CARDS),
    sections: computed(() => SECTIONS),
    cardModels: computed(() => [ROOT_CUT, WORD]),
    marks: computed(() => NO_MARKS),
    errorMessage: computed(() => ''),
  },
  schedule: {
    scheduled: computed(() => ({ path: 'Sanskrit.md', name: 'Sanskrit', errorMessage: '' })),
    choices: computed(() => [
      { path: '', name: 'Defaults' },
      { path: 'Sanskrit.md', name: 'Sanskrit' },
      { path: 'Anatomy.md', name: 'Anatomy' },
    ]),
    setSchedule: fn(),
    refresh: fn(async () => undefined),
  },
  actions: {
    addCard: fn(),
    removeCard: fn(),
    moveCard: fn(),
    writeCardField: fn(),
    addSection: fn(),
    renameSection: fn(),
    removeSection: fn(),
  },
  file: {
    keepMine: fn(),
    takeFile: fn(),
    flush: fn(async () => undefined),
    close: fn(async () => true),
    discard: fn(),
    setChanging: fn(),
  },
}
