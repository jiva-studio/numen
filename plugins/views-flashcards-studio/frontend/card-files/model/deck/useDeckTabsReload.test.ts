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

describe('a section of a deck the window holds', () => {
  it('is made at the end, and reaches the vault with the deck', async () => {
    const { decks, tab, wrote } = await open()

    tab.actions.addSection('Roots')
    expect(tab.data.sections.value.map((section) => section.name)).toStrictEqual(['Roots'])

    await decks.store.flush()
    expect(wrote()[0]?.sections).toStrictEqual([{ name: 'Roots', preamble: '' }])
  })

  it('takes the name it was given', async () => {
    const { tab } = await open({ sections: [{ name: 'Roots', preamble: '' }] })

    tab.actions.renameSection(tab.data.sections.value[0]?.id ?? '', 'Roots and shoots')

    expect(tab.data.sections.value.map((section) => section.name)).toStrictEqual([
      'Roots and shoots',
    ])
  })

  it('removes its heading and nothing else when it is removed', async () => {
    const { tab } = await open({
      sections: [{ name: 'Roots', preamble: '' }],
      cards: CARDS.map((card) => ({ ...card, sectionIndex: 0 })),
    })

    expect(tab.data.deckCards.value.map((card) => card.section)).toStrictEqual([
      tab.data.sections.value[0]?.id,
      tab.data.sections.value[0]?.id,
    ])

    tab.actions.removeSection(tab.data.sections.value[0]?.id ?? '')

    expect(tab.data.sections.value).toStrictEqual([])
    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca'])
    expect(tab.data.deckCards.value.map((card) => card.section)).toStrictEqual([null, null])
  })
})

describe('the vault changing under the window', () => {
  it('asks for no card model while the window holds no deck', async () => {
    const one = vault()
    const { decks } = useDeckTabs(one.core, one.presets)

    decks.applyPathChanges(['Notes.md'])
    await settle()

    expect(one.getListCount()).toBe(0)
  })

  it('lists them again once a deck is open', async () => {
    const { decks, getListCount: listed } = await open()

    decks.applyPathChanges(['Notes.md'])
    await settle()

    expect(listed()).toBe(2)
  })
})

describe('a deck read again under the window', () => {
  /** Everything the tab hands the grid to draw. */
  const getTabSnapshot = (tab: DeckTabState) => ({
    deck: tab.data.deck.value,
    deckCards: tab.data.deckCards.value,
    cardModels: tab.data.cardModels.value,
    marks: tab.data.marks.value,
  })

  // The file has a problem that applies to one card, so a mark that disappears
  // is observable.
  const withoutCardModel: DeckProblem = {
    kind: 'cardWithoutACardModel',
    card: 1,
    template: null,
    field: '',
    text: 'a card under no card model',
  }

  it('leaves what the grid is drawing standing, where the file reads the same', async () => {
    const one = await open({ problems: [withoutCardModel] })
    const was = getTabSnapshot(one.tab)

    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    // Each of them the same thing, and not merely a thing that reads the same:
    // a card under the keyboard is redrawn by anything else.
    expect(getTabSnapshot(one.tab)).toStrictEqual(was)
    expect(one.tab.data.deck.value).toBe(was.deck)
    expect(one.tab.data.deckCards.value).toBe(was.deckCards)
    expect(one.tab.data.cardModels.value).toBe(was.cardModels)
    expect(one.tab.data.marks.value).toBe(was.marks)
  })

  it('leaves each mark standing on the card the grid is drawing', async () => {
    const one = await open({ problems: [withoutCardModel] })
    // The card the grid is drawing, under the identity it was drawn with.
    const second = one.tab.data.deck.value.cards[1]?.id ?? ''

    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.marks.value.at.get(second)).toStrictEqual(['a card under no card model'])
  })

  /* A card the file could not name was drawn under an identity the window
     minted. The reading that names it is that same card, so the tile it is
     being typed into stands, and the caret with it. */
  it('keeps the identity of a card the file has named since it was drawn', async () => {
    const one = await open()
    one.tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    const createdItem = one.tab.data.deck.value.cards.at(-1)?.id ?? ''
    await one.decks.store.flushPending(one.tab.id)

    // The deck was made whole where it was written: the card carries the card id
    // the core minted and the heading it read from the first field.
    one.setCards([
      ...CARDS,
      {
        cardId: 'w9s5jd2b1k',
        sectionIndex: null,
        heading: 'Vicuña',
        cardModelLink: 'Animal',
        cardModelPath: 'Animal.md',
        preamble: '',
        values: [{ field: 'Name', text: 'Vicuña' }],
      },
    ])
    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.deck.value.cards.at(-1)?.id).toBe(createdItem)
    expect(one.tab.data.deck.value.cards.at(-1)?.cardId).toBe('w9s5jd2b1k')
    expect(one.tab.data.deckCards.value.at(-1)?.id).toBe(createdItem)
  })

  it('keeps the identity of a section the file still holds', async () => {
    const one = await open({ sections: [{ name: 'Roots', preamble: '' }] })
    const status = one.tab.data.deck.value.sections[0]?.id ?? ''
    one.tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await one.decks.store.flushPending(one.tab.id)

    one.setCards([
      ...CARDS,
      {
        cardId: 'w9s5jd2b1k',
        sectionIndex: null,
        heading: 'Vicuña',
        cardModelLink: 'Animal',
        cardModelPath: 'Animal.md',
        preamble: '',
        values: [{ field: 'Name', text: 'Vicuña' }],
      },
    ])
    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.deck.value.sections[0]?.id).toBe(status)
  })

  /* A heading is read back off a card's first field wherever the deck is
     written, so a deck reading as the one on screen leaves it standing. What
     the file says the heading is, though, is what the deck carries: nothing
     draws it and nothing is typed into it, so taking it moves nothing under
     the hand and the next write does not put the old one back. */
  it('takes a heading the file carries while the deck on screen remains', async () => {
    const one = await open()
    const status = one.tab.data.deck.value.cards[0]?.id ?? ''

    one.setCards(
      CARDS.map((card, index) => (index === 0 ? { ...card, heading: 'Llama and yak' } : card)),
    )
    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.deck.value.cards[0]?.heading).toBe('Llama and yak')
    expect(one.tab.data.deck.value.cards[0]?.id).toBe(status)
  })

  /* A section is unaffected by what the cards do. A card written into the file from
     somewhere else is a reading of a different length, and the sections of it
     are the sections that were already drawn. */
  it('keeps it where the file gained a card the window did not write', async () => {
    const one = await open({ sections: [{ name: 'Roots', preamble: '' }] })
    const status = one.tab.data.deck.value.sections[0]?.id ?? ''

    one.setCards([
      ...CARDS,
      {
        cardId: 'w9s5jd2b1k',
        sectionIndex: null,
        heading: 'Vicuña',
        cardModelLink: 'Animal',
        cardModelPath: 'Animal.md',
        preamble: '',
        values: [{ field: 'Name', text: 'Vicuña' }],
      },
    ])
    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.deck.value.cards).toHaveLength(CARDS.length + 1)
    expect(one.tab.data.deck.value.sections[0]?.id).toBe(status)
  })

  /* A write takes time while the user keeps typing. The card
     that comes back named carries what it windowTabs when it was sent, and what is
     being typed into is the same card. */
  it('keeps it where the typing went on while the write was away', async () => {
    const one = await open()
    one.tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vic' }], null)
    const createdItem = one.tab.data.deck.value.cards.at(-1)?.id ?? ''
    await one.decks.store.flushPending(one.tab.id)

    one.tab.actions.writeCardField(createdItem, 'Name', 1, 'Vicuña')

    one.setCards([
      ...CARDS,
      {
        cardId: 'w9s5jd2b1k',
        sectionIndex: null,
        heading: 'Vic',
        cardModelLink: 'Animal',
        cardModelPath: 'Animal.md',
        preamble: '',
        values: [{ field: 'Name', text: 'Vic' }],
      },
    ])
    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.deck.value.cards.at(-1)?.id).toBe(createdItem)
  })

  it('draws the file again where it was written from somewhere else', async () => {
    const one = await open()
    const was = getTabSnapshot(one.tab)

    one.setCards([
      {
        cardId: 'w9s5jd2b1k',
        sectionIndex: null,
        heading: 'Vicuña',
        cardModelLink: 'Animal',
        cardModelPath: 'Animal.md',
        preamble: '',
        values: [{ field: 'Name', text: 'Vicuña' }],
      },
    ])
    one.decks.applyPathChanges(['Animals.md'])
    await settle()

    expect(one.tab.data.deckCards.value.map((card) => card.id)).toStrictEqual(['w9s5jd2b1k'])
    expect(one.tab.data.deck.value).not.toBe(was.deck)
  })
})

describe('a deck renamed under the window', () => {
  /** The file the deck was opened at, under the name it was given instead. */
  const renameDeck = (one: Awaited<ReturnType<typeof open>>) =>
    one.decks.applyPathChanges(['Beasts.md'], [{ from: 'Animals.md', to: 'Beasts.md' }])

  it('is the tab it has when it is requested for at the name it now carries', async () => {
    const one = await open()

    renameDeck(one)
    await settle()
    await one.windowTabs.openTab(DECK, 'Beasts.md')
    await settle()

    expect(one.decks.store.getOpenIds()).toHaveLength(1)
    expect(one.windowTabs.each(DECK)).toHaveLength(1)
  })

  it('keeps what the vault returned about it, which remains at the name it went to', async () => {
    const one = await open({
      problems: [
        {
          kind: 'cardWithoutACardModel',
          card: 1,
          template: null,
          field: '',
          text: 'a card under no card model',
        },
      ],
    })

    renameDeck(one)

    // Before the read of the file under its new name has answered.
    expect(one.tab.data.marks.value.at.size).toBe(1)
  })

  it('is called what the file was called, before the name it went to is read', async () => {
    const one = await open()

    renameDeck(one)

    expect(one.decks.getTitle('Beasts.md')).toBe('Animals')
  })
})

describe('a deck whose tab has gone', () => {
  it('is nothing the window still says a word about', async () => {
    const one = await open()
    expect(one.decks.getTitle('Animals.md')).toBe('Animals')

    one.windowTabs.requestClose(one.id)
    await settle()

    expect(one.decks.getTitle('Animals.md')).toBe('Animals.md')
  })
})

describe('a deck the vault could not be reached for', () => {
  it('says the vault could not be reached, where the read reached nothing', async () => {
    const { tab } = await open({ isUnreachable: true })

    expect(tab.data.errorMessage.value).toBe(words.unreachable)
  })

  it('says the file could not be written, where that is what failed', async () => {
    const { decks, tab } = await open({ wrote: 'unreadable' })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flushPending(decks.store.getOpenIds()[0] ?? '')

    expect(tab.data.errorMessage.value).toBe(words.notSaved)
  })
})

describe('the card models a listing did not answer with', () => {
  it('are requested for again when the deck arrives back on screen', async () => {
    const one = await open({ unlisted: 1 })
    expect(one.tab.data.cardModels.value).toStrictEqual([])

    one.decks.kind.onShow?.(one.tab, one.id)
    await settle()

    expect(one.tab.data.cardModels.value).toStrictEqual([
      { name: 'Animal', fields: ['Name', 'Height'] },
    ])
  })
})
