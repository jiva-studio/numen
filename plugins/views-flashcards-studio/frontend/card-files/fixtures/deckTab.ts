/** A deck tab open over a fake vault that records what is written into it. */
import { StopReason } from '../../lib/stop'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { DEFAULTS, NO_BOUNDS, NO_CURVE_POINT, type Preset, type Presets } from '../../lib/presets'
import { createMockTabWindow } from '@numen/plugin-sdk/testing'
import { DECK, useDeckTabs } from '../model/deck/useDeckTabs'
import { createBufferRecorder, loadFile } from '../../fixtures/bufferRecorder'
import { DeckTab } from '../../editor'
import type {
  Cards,
  CardsFailure,
  DeckProblem,
  ErrorCode,
  VaultCard,
  VaultSection,
} from '../../types'
import type { DeckTabState } from '../../lib/tabs'

const createDeckWindow = (cards: Cards, presets: Presets) => {
  const windowTabs = createMockTabWindow()
  const buffers = createBufferRecorder()
  const decks = useDeckTabs(cards, presets, {
    buffers: buffers.host,
    component: DeckTab,
  })
  windowTabs.register(decks.kind)
  return { windowTabs, buffers, decks }
}

/** A preset that schedules, which is what every preset here is. */
const SCHEDULING = { stops: StopReason.NOTHING, stopsOn: StopReason.NOTHING } satisfies Pick<
  Preset,
  'stops' | 'stopsOn'
>

export const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

// The two cards reference one card model in two ways: by a path from the root,
// and by a name with an alias. Both resolve to the file the vault reports.
export const CARDS: readonly VaultCard[] = [
  {
    cardId: 'k7m2xq9fzp',
    sectionIndex: null,
    heading: 'Llama',
    cardModelLink: 'cards/Animal',
    cardModelPath: 'Animal.md',
    preamble: '',
    values: [
      { field: 'Name', text: 'Llama' },
      { field: 'Height', text: 'about 45"' },
    ],
  },
  {
    cardId: '3n8vr4tqch',
    sectionIndex: null,
    heading: 'Alpaca',
    cardModelLink: 'Animal|животное',
    cardModelPath: 'Animal.md',
    preamble: '',
    values: [{ field: 'Name', text: 'Alpaca' }],
  },
]

export const getCardName = (card: Pick<VaultCard, 'values'>) => card.values[0]?.text || '—'

/** What the fake vault answers with. Left out, it answers with one deck of two cards. A test changes them as it goes. */
interface VaultAnswers {
  error?: ErrorCode
  problems?: readonly DeckProblem[]
  bound?: number
  cards?: readonly VaultCard[]
  sections?: readonly { name: string; preamble: string }[]
  isUnreachable?: boolean
  wrote?: CardsFailure
  by?: string
  notScheduled?: ErrorCode
}

/** The card id the fake vault gives the card at a place. */
export const getGivenCardId = (index: number): string => `given00000${index}`

const makeCardWhole = (card: VaultCard, index: number): VaultCard => ({
  ...card,
  cardId: card.cardId || getGivenCardId(index),
  heading: card.values[0]?.text.trim() ?? '',
  cardModelPath: 'Animal.md',
  values: card.values.map(({ field, text }) => ({ field, text: text.trimEnd() })),
})

const createVault = (answers: VaultAnswers) => {
  const content: string[] = []
  /** Each deck as written to the vault, to check what a card carries. */
  const wrote: Parameters<Cards['writeDeck']>[1][] = []
  const observed: (string | null)[] = []
  let version = 1
  let cards: readonly VaultCard[] = answers.cards ?? CARDS
  let sections: readonly VaultSection[] = answers.sections ?? []

  const core: Cards = {
    cardModels: async () => ({
      cardModels: [{ path: 'Animal.md', title: 'Animal', fields: ['Name', 'Height'] }],
      total: 1,
    }),
    createDeck: async (title) => ({ ok: true, value: { path: `${title}.md` } }),
    createCardModel: async (title) => ({ ok: true, value: { path: `${title}.md` } }),
    renameField: async () => asValue({ decks: [], cards: 0, notWritten: [], at: '' }),
    readDeck: async (path) => {
      if (answers.isUnreachable) throw new Error('out of reach')
      if (answers.error) {
        return asFailure({ code: answers.error, bound: answers.bound ?? 0 })
      }
      return asValue({
        deck: {
          path,
          title: 'Animals',
          preamble: '',
          cards,
          sections,
          tail: '',
          problems: answers.problems ?? [],
        },
        at: `version ${version}`,
      })
    },
    writeDeck: async (path, deck, presented) => {
      content.push(`${path} ${deck.cards.map(getCardName).join(', ') || '—'}`)
      wrote.push(deck)
      observed.push(presented)
      if (answers.wrote) return asFailure({ code: answers.wrote, bound: answers.bound ?? 0 })
      version += 1
      cards = deck.cards.map(makeCardWhole)
      sections = deck.sections
      return asValue({ at: `version ${version}` })
    },
    readCardModel: async () => asFailure('notFound' as const),
    writeCardModel: async () => asValue({ at: '' }),
  }

  /** Which preset the deck names, as the vault answers it. */
  let presetPath = answers.by ?? ''
  /** Every deck assigned to a preset, as requested by the window. */
  const attached: { deck: string; preset: string; seen: string }[] = []

  const presets: Presets = {
    read: async (path) =>
      asValue({
        preset: { path, title: 'Sanskrit', settings: DEFAULTS, problems: [], ...SCHEDULING },
        at: '',
        version: 1n,
        bounds: NO_BOUNDS,
      }),
    list: async () => [
      { path: 'Sanskrit.md', title: 'Sanskrit' },
      { path: 'presets/Slow.md', title: '' },
    ],
    createPreset: async () => asValue({ path: '' }),
    getDeckPreset: async () =>
      asValue({
        preset: {
          path: presetPath,
          title: presetPath === 'Sanskrit.md' ? 'Sanskrit' : '',
          settings: DEFAULTS,
          problems: [],
          ...SCHEDULING,
        },
        at: '',
        version: 1n,
        bounds: NO_BOUNDS,
      }),
    scheduleDeck: async (deck, preset, observed) => {
      attached.push({ deck, preset, seen: observed })
      if (answers.notScheduled) return asFailure(answers.notScheduled)
      presetPath = preset
      return asValue({ at: 'scheduled', version: 2n })
    },
    write: async () => asValue({ at: '', version: 1n }),
    getCurve: async () => ({
      goal: 'minutes',
      grid: [],
      days: [],
      at: [],
      now: NO_CURVE_POINT,
      suggested: NO_CURVE_POINT,
      decks: 0,
      cards: 0,
      overdue: 0,
      unbegun: 0,
      isHonest: true,
    }),
  }

  return {
    core,
    presets,
    attached,
    written: content,
    wrote: () => wrote,
    observed,
    /** The file written from somewhere else, which the next read answers with. */
    setCards: (next: readonly VaultCard[]) => {
      version += 1
      cards = next
    },
  }
}

/** A deck open in a tab whose file is not read yet. */
export const openUnreadDeck = async (answers: VaultAnswers = {}, path = 'Animals.md') => {
  const one = createVault(answers)
  const { windowTabs, buffers, decks } = createDeckWindow(one.core, one.presets)
  const id = await windowTabs.openTab(DECK, path)
  await settle()
  const tab = windowTabs.getTabState<DeckTabState>(id) as DeckTabState
  return { ...one, windowTabs, buffers, buffer: buffers.getLast(), decks, id, tab }
}

/** A deck open in a tab that shows its file. */
export const openDeck = async (answers: VaultAnswers = {}, path = 'Animals.md') => {
  const one = await openUnreadDeck(answers, path)
  await loadFile(one.buffer)
  one.buffer.setState({ status: 'clean' })
  return one
}
