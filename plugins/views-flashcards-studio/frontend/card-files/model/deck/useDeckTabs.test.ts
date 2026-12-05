/**
 * What a deck tab holds, tested without a screen: what it reads, what it writes
 * back, and its behavior when the file changed after it was read.
 */
import { describe, expect, it } from 'vitest'
import { StopReason } from '../../../lib/stop'
import { asFailure, asValue } from '@numen/plugin-sdk'
import type { Preset } from '../../../lib/presets'
import {
  DEFAULTS,
  NO_CURVE_POINT,
  NO_BOUNDS,
  type PresetChoice,
  type Presets,
} from '../../../lib/presets'
import { createMockBufferHost, createMockTabWindow } from '@numen/plugin-sdk/testing'
import { DECK } from './kind'
import { useDeckTabs as useDeckTabsOriginal } from './useDeckTabs'
import { WORDS as words } from '../../../words'
import { DeckTab } from '../../../editor'
import type { ErrorCode, Cards, VaultCard, DeckProblem } from '../../../types'
import type { DeckTabState } from '../../../lib/tabs'

const useDeckTabs = (cards: Cards, presets: Presets) => {
  const windowTabs = createMockTabWindow()
  const buffers = createMockBufferHost()
  const decks = useDeckTabsOriginal(cards, presets, {
    buffers,
    closeTab: windowTabs.finishClose,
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

const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

// The two cards reference one card model in two ways: by a path from the root,
// and by a name with an alias. Both resolve to the file the vault reports.
const CARDS: readonly VaultCard[] = [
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

const getCardName = (card: { values: readonly { field: string; text: string }[] }): string =>
  card.values[0]?.text || '—'

const vault = (
  answers: {
    error?: ErrorCode | 'changed'
    problems?: readonly DeckProblem[]
    bound?: number
    isChanged?: boolean
    cards?: readonly VaultCard[]
    sections?: readonly { name: string; preamble: string }[]
    isUnreachable?: boolean
    wrote?: ErrorCode
    unlisted?: number
    presets?: readonly PresetChoice[]
    by?: string
    saying?: string
    notScheduled?: ErrorCode
    hasSchedulingChanged?: boolean
  } = {},
) => {
  const content: string[] = []
  /** Each deck as written to the vault, to check what a card carries. */
  const wrote: Parameters<Cards['writeDeck']>[1][] = []
  const observed: (string | null)[] = []
  let reads = 0
  let cards: readonly VaultCard[] = answers.cards ?? CARDS

  let items = 0

  const core: Cards = {
    cardModels: async () => {
      items += 1
      if (items <= (answers.unlisted ?? 0)) throw new Error('out of reach')
      return {
        cardModels: [{ path: 'Animal.md', title: 'Animal', fields: ['Name', 'Height'] }],
        total: 1,
      }
    },
    createDeck: async (title) => ({ ok: true, value: { path: `${title}.md` } }),
    createCardModel: async (title) => ({ ok: true, value: { path: `${title}.md` } }),
    renameField: async () => asValue({ decks: [], cards: 0, notWritten: [], at: '' }),
    readDeck: async (path) => {
      reads += 1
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
          sections: answers.sections ?? [],
          tail: '',
          problems: answers.problems ?? [],
        },
        at: `read ${reads}`,
      })
    },
    writeDeck: async (path, deck, presented) => {
      content.push(`${path} ${deck.cards.map(getCardName).join(', ') || '—'}`)
      wrote.push(deck)
      observed.push(presented)
      if (answers.wrote) return asFailure({ code: answers.wrote, bound: 0 })
      if (answers.isChanged) return asFailure({ code: 'changed' as const, bound: 0 })
      cards = deck.cards
      return asValue({ at: 'written' })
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
    list: async () =>
      answers.presets ?? [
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
          problems: answers.saying ? [answers.saying] : [],
          ...SCHEDULING,
        },
        at: '',
        version: 1n,
        bounds: NO_BOUNDS,
      }),
    scheduleDeck: async (deck, preset, observed) => {
      attached.push({ deck, preset, seen: observed })
      if (answers.notScheduled) return asFailure(answers.notScheduled)
      if (answers.hasSchedulingChanged) return asFailure('changed' as const)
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
    seen: observed,
    observed,
    getReadCount: () => reads,
    getListCount: () => items,
    /** The file written from somewhere else, which the next read answers with. */
    setCards: (next: readonly VaultCard[]) => {
      cards = next
    },
  }
}

const open = async (answers: Parameters<typeof vault>[0] = {}, path = 'Animals.md') => {
  const one = vault(answers)
  const { windowTabs, buffers, decks } = useDeckTabs(one.core, one.presets)
  const id = await windowTabs.openTab(DECK, path)
  await settle()
  const tab = windowTabs.getTabState<DeckTabState>(id) as DeckTabState
  return { ...one, windowTabs, buffers, decks, id, tab }
}

describe('a deck opened', () => {
  it('draws the cards the vault read, in the order the file had them', async () => {
    const { tab } = await open()

    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca'])
  })

  it('knows each card by the card id the file carries for it', async () => {
    const { tab } = await open()

    expect(tab.data.deck.value.cards.map((card) => card.id)).toStrictEqual([
      'k7m2xq9fzp',
      '3n8vr4tqch',
    ])
    expect(tab.data.deckCards.value.map((card) => card.id)).toStrictEqual([
      'k7m2xq9fzp',
      '3n8vr4tqch',
    ])
  })

  it('draws the sections the vault read, each under an identity of its own', async () => {
    const { tab } = await open({ sections: [{ name: 'Roots', preamble: '' }] })

    expect(tab.data.sections.value.map((section) => section.name)).toStrictEqual(['Roots'])
    expect(tab.data.sections.value[0]?.id).toBeTruthy()
  })

  it('is called what the file is called', async () => {
    const { decks, id, windowTabs } = await open()

    expect(decks.kind.getTitle?.(windowTabs.getTabState<DeckTabState>(id) as DeckTabState)).toBe(
      'Animals',
    )
  })

  it('offers every card model the vault holds as a cut', async () => {
    const { tab } = await open()

    expect(tab.data.cardModels.value).toStrictEqual([
      { name: 'Animal', fields: ['Name', 'Height'] },
    ])
  })

  it('draws each card under the card model its wikilink reached', async () => {
    const { tab } = await open()

    expect(tab.data.deckCards.value.map((card) => card.cardModel)).toStrictEqual([
      'Animal',
      'Animal',
    ])
  })

  it('is one tab per file, so the same deck requested for twice is the tab it has', async () => {
    const { windowTabs, id } = await open()

    const again = await windowTabs.openTab(DECK, 'Animals.md')

    expect(again).toBe(id)
  })

  it('carries no mark while nothing is unwritten', async () => {
    const { decks, tab } = await open()

    expect(decks.kind.getMark?.(tab)).toBeUndefined()
  })
})

describe('a card written in a deck', () => {
  it('remains in the deck the tab draws', async () => {
    const { tab } = await open()

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)

    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca', 'Vicuña'])
  })

  it('is placed under where the vault files the card model it was cut by', async () => {
    const { tab } = await open()

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.deck.value.cards.at(-1)?.cardModelPath).toBe('Animal.md')
  })

  it('carries no card id, which is written where the deck is made whole', async () => {
    const { tab } = await open()

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.deck.value.cards.at(-1)?.cardId).toBe('')
  })

  it('leaves the tab unsaved, and marks it', async () => {
    const { decks, tab } = await open()

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.note.value.state).toBe('unsaved')
    expect(decks.kind.getMark?.(tab)).toBe('unsaved')
  })

  it('reaches the vault as the cards of that file, with the file it was read from', async () => {
    const { decks, tab, written: savedFiles, observed: observedRanks } = await open()

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flush()

    expect(savedFiles).toStrictEqual(['Animals.md Llama, Alpaca, Vicuña'])
    expect(observedRanks).toStrictEqual(['read 1'])
  })

  it('reaches the vault carrying the card id and the heading the file gave it', async () => {
    const { decks, tab, wrote } = await open()

    tab.actions.writeCardField('k7m2xq9fzp', 'Height', 1, 'about 46"')
    await decks.store.flush()

    expect(wrote()[0]?.cards[0]?.cardId).toBe('k7m2xq9fzp')
    expect(wrote()[0]?.cards[0]?.heading).toBe('Llama')
  })

  it('writes nothing where nothing was touched', async () => {
    const { decks, written: savedFiles } = await open()

    await decks.store.flush()

    expect(savedFiles).toStrictEqual([])
  })
})

describe('a deck whose file moved past what was read', () => {
  it('is stale once the write arrives back saying the file changed', async () => {
    const { decks, tab } = await open({ isChanged: true })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flush()

    expect(tab.data.note.value.state).toBe('stale')
  })

  it('keeps what the person wrote when they say so, over whatever the file holds', async () => {
    const {
      decks,
      tab,
      written: savedFiles,
      observed: observedRanks,
    } = await open({ isChanged: true })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flush()
    tab.file.keepMine()
    await settle()

    expect(savedFiles).toHaveLength(2)
    expect(observedRanks[1]).toBeNull()
  })

  it('reads the file again when the person accepts its contents', async () => {
    const { decks, tab, getReadCount } = await open({ isChanged: true })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flush()
    tab.file.takeFile()
    await settle()

    expect(getReadCount()).toBe(2)
    expect(tab.data.note.value.state).toBe('clean')
    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca'])
  })
})

describe('a deck the vault rejected', () => {
  it('says which bound it is over, and draws no card', async () => {
    const { tab } = await open({ error: 'deckTooLarge', bound: 8388608 })

    expect(tab.data.errorMessage.value).toBe(words.tooLarge(8388608))
    expect(tab.data.deck.value.cards).toStrictEqual([])
  })

  it('says the note is not a deck where that is what it is', async () => {
    const { tab } = await open({ error: 'notADeck' })

    expect(tab.data.errorMessage.value).toBe(words.notADeck)
  })

  it('says nothing where the deck was read', async () => {
    const { tab } = await open()

    expect(tab.data.errorMessage.value).toBe('')
  })
})

describe('what is wrong with a deck', () => {
  const withoutCardModel: DeckProblem = {
    kind: 'cardWithoutACardModel',
    card: 1,
    template: null,
    field: '',
    text: 'a card under no card model',
  }

  it('remains against the card it was read against', async () => {
    const { tab } = await open({ problems: [withoutCardModel] })

    const marks = tab.data.marks.value
    const second = tab.data.deck.value.cards[1]?.id ?? ''
    expect(marks.at.get(second)).toStrictEqual(['a card under no card model'])
  })

  it('remains against no other card', async () => {
    const { tab } = await open({ problems: [withoutCardModel] })

    const first = tab.data.deck.value.cards[0]?.id ?? ''
    expect(tab.data.marks.value.at.has(first)).toBe(false)
  })

  it('is nothing at all where the vault reported none', async () => {
    const { tab } = await open()

    expect(tab.data.marks.value.at.size).toBe(0)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })
})

describe('a value written over', () => {
  // One card model named three ways: by a path, by a name carrying an alias, and
  // by the identifier of the note.
  const WRITTEN = ['cards/Animal', 'Animal|животное', 'note://01J3ZQ8W0T7K9V2M4N6P8R0S1T']

  /** A deck of one card, under the wikilink it wrote for its card model. */
  const createOneCard = (cardModel: string, cardModelPath = 'Animal.md'): readonly VaultCard[] => [
    {
      cardId: 'k7m2xq9fzp',
      sectionIndex: null,
      heading: 'Llama',
      cardModelLink: cardModel,
      cardModelPath,
      preamble: '',
      values: [{ field: 'Name', text: 'Llama' }],
    },
  ]

  /** A card writing one field twice, which the grid draws two boxes. */
  const twice: readonly VaultCard[] = [
    {
      cardId: 'k7m2xq9fzp',
      sectionIndex: null,
      heading: 'Llama',
      cardModelLink: 'Animal',
      cardModelPath: 'Animal.md',
      preamble: '',
      values: [
        { field: 'Name', text: 'Llama' },
        { field: 'Name', text: 'Alpaca' },
      ],
    },
  ]

  it('is placed under the first field, whatever the card wrote in its brackets', async () => {
    for (const one of WRITTEN) {
      const { tab } = await open({ cards: createOneCard(one) })

      tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

      expect(tab.data.deck.value.cards[0]?.values).toStrictEqual([
        { field: 'Name', text: 'Vicuña' },
      ])
    }
  })

  it('is written after the rest where the field is another one the card model declares', async () => {
    const { tab } = await open({ cards: createOneCard('cards/Animal') })

    tab.actions.writeCardField('k7m2xq9fzp', 'Height', 1, 'about 45"')

    expect(tab.data.deck.value.cards[0]?.values).toStrictEqual([
      { field: 'Name', text: 'Llama' },
      { field: 'Height', text: 'about 45"' },
    ])
  })

  it('is the one of two under a field that was typed in, and the other remains', async () => {
    const { tab } = await open({ cards: twice })

    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 2, 'Vicuña')

    expect(tab.data.deck.value.cards[0]?.values).toStrictEqual([
      { field: 'Name', text: 'Llama' },
      { field: 'Name', text: 'Vicuña' },
    ])
  })

  it('is written for a card whose link reached no card model', async () => {
    const { tab } = await open({ cards: createOneCard('Gone', '') })

    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

    expect(tab.data.deck.value.cards[0]?.values).toStrictEqual([{ field: 'Name', text: 'Vicuña' }])
  })

  it('leaves the heading the file gave the card exactly currently', async () => {
    const { tab } = await open({ cards: createOneCard('Gone', '') })

    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

    expect(tab.data.deck.value.cards[0]?.heading).toBe('Llama')
  })
})
