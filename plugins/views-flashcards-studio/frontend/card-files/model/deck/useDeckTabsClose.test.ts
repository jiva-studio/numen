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

describe('the preset a deck is scheduled by', () => {
  it('is what the vault says the deck names', async () => {
    const { tab } = await open({ by: 'Sanskrit.md' })

    expect(tab.schedule.scheduled.value).toStrictEqual({
      path: 'Sanskrit.md',
      name: 'Sanskrit',
      errorMessage: '',
    })
  })

  it('is the defaults for a deck naming none', async () => {
    const { tab } = await open()

    expect(tab.schedule.scheduled.value).toStrictEqual({
      path: '',
      name: words.defaults,
      errorMessage: '',
    })
  })

  it('offers the defaults first, and a preset nothing names by its file', async () => {
    const { tab } = await open()

    expect(tab.schedule.choices.value).toStrictEqual([
      { path: '', name: words.defaults },
      { path: 'Sanskrit.md', name: 'Sanskrit' },
      { path: 'presets/Slow.md', name: 'Slow.md' },
    ])
  })

  it('carries the file the deck was read at, so a write lands on what was read', async () => {
    const { tab, attached } = await open()

    tab.schedule.setSchedule('Sanskrit.md')
    await settle()

    expect(attached).toStrictEqual([{ deck: 'Animals.md', preset: 'Sanskrit.md', seen: 'read 1' }])
  })

  it('writes the unsaved deck changes before it writes the preset', async () => {
    const { tab, attached, written: savedFiles } = await open()
    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

    tab.schedule.setSchedule('Sanskrit.md')
    await settle()

    expect(savedFiles).toStrictEqual(['Animals.md Vicuña, Alpaca'])
    expect(attached.map((one) => one.preset)).toStrictEqual(['Sanskrit.md'])
    // The deck was written first, so what the preset write presents is the file
    // that write made.
    expect(attached[0]?.seen).toBe('written')
  })

  it('reads the deck again, so the tab writes against the file the choice made', async () => {
    const { tab, getReadCount } = await open()
    const was = getReadCount()

    tab.schedule.setSchedule('Sanskrit.md')
    await settle()

    expect(getReadCount()).toBeGreaterThan(was)
    expect(tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
  })

  it('says a choice the vault would not write, and leaves the preset standing', async () => {
    const { tab } = await open({ by: 'Sanskrit.md', notScheduled: 'notAPreset' })

    tab.schedule.setSchedule('presets/Slow.md')
    await settle()

    expect(tab.schedule.scheduled.value.errorMessage).toBe(words.notScheduled)
    expect(tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
  })

  it('says a deck the file moved past since the window read it', async () => {
    const { tab } = await open({ hasSchedulingChanged: true })

    tab.schedule.setSchedule('Sanskrit.md')
    await settle()

    expect(tab.schedule.scheduled.value.errorMessage).toBe(words.notScheduledChanged)
    expect(tab.schedule.scheduled.value.path).toBe('')
  })

  it('says what the deck names and the vault does not hold', async () => {
    const { tab } = await open({ saying: 'Sanskrit reaches no note, and the defaults stand' })

    expect(tab.schedule.scheduled.value.path).toBe('')
    expect(tab.schedule.scheduled.value.errorMessage).toContain('reaches no note')
  })
})

describe('a deck the vault rejected', () => {
  it('draws no mark, since nothing was read to mark', async () => {
    const { tab } = await open({ error: 'notADeck' })

    expect(tab.data.marks.value.fields.size).toBe(0)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })

  it('fails under the code the vault gave', async () => {
    const { tab } = await open({ error: 'deckTooLarge', bound: 10 })

    expect(tab.data.note.value.error).toBe('tooLarge')
  })

  it('fails as not a deck where the code names no error', async () => {
    const { tab } = await open({ error: 'changed' })

    expect(tab.data.note.value.error).toBe('notANote')
  })
})

describe('a card standing in a deck that was turned', () => {
  it('is the card it was before the turn', async () => {
    const { tab } = await open()
    const llama = tab.data.deck.value.cards[0]

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.deck.value.cards[0]).toBe(llama)
  })
})

describe('a deck tab closed', () => {
  it('goes from the window, with the transcript about its file', async () => {
    const one = await open()

    one.tab.file.close(one.id)
    await settle()

    expect(one.windowTabs.each(DECK)).toHaveLength(0)
    expect(one.decks.getTitle('Animals.md')).toBe('Animals.md')
  })

  it('forgets the transcript about its file while a tab at another file stays', async () => {
    const one = await open()
    await one.windowTabs.openTab(DECK, 'Beasts.md')
    await settle()

    one.tab.file.close(one.id)
    await settle()

    expect(one.decks.getTitle('Animals.md')).toBe('Animals.md')
    expect(one.decks.getTitle('Beasts.md')).toBe('Animals')
  })

  it('stays where the file moved past its contents', async () => {
    const one = await open({ isChanged: true })
    one.tab.actions.addCard('Animal', [], null)
    await one.decks.store.flush()

    one.tab.file.close(one.id)
    await settle()

    expect(one.windowTabs.each(DECK)).toHaveLength(1)
    expect(one.decks.getTitle('Animals.md')).toBe('Animals')
  })

  it('keeps the transcript about a file another tab still remains at', async () => {
    const one = await open()
    await one.windowTabs.openTab(DECK, 'Beasts.md')
    await settle()
    one.decks.applyPathChanges(['Animals.md'], [{ from: 'Beasts.md', to: 'Animals.md' }])
    await settle()
    expect(one.decks.store.getPath('deck:Beasts.md')).toBe('Animals.md')

    one.tab.file.close(one.id)
    await settle()

    expect(one.decks.getTitle('Animals.md')).toBe('Animals')
  })

  it('forgets the preset its file was scheduled by', async () => {
    const one = await open({ by: 'Sanskrit.md' })
    expect(one.tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
    one.tab.file.close(one.id)
    await settle()
    one.presets.getDeckPreset = () => new Promise(() => undefined)

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    expect(state.schedule.scheduled.value.path).toBe('')
  })

  it('drops what it received about the preset it chose', async () => {
    const one = await open({ notScheduled: 'unreadable' })
    one.tab.schedule.setSchedule('Sanskrit.md')
    await settle()
    expect(one.tab.schedule.scheduled.value.errorMessage).toBe(words.notScheduled)
    one.tab.file.close(one.id)
    await settle()

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')
    await settle()

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    expect(state.schedule.scheduled.value.errorMessage).toBe('')
  })

  it('forgets the deck it drew, so the file is read again under new identities', async () => {
    const unmarked = CARDS.map((one) => ({ ...one, cardId: '' }))
    const one = await open({ cards: unmarked })
    const before = one.tab.data.deck.value.cards.map((card) => card.id)
    one.tab.file.close(one.id)
    await settle()

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')
    await settle()

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    const after = state.data.deck.value.cards.map((card) => card.id)
    expect(after).toHaveLength(2)
    expect(after).not.toStrictEqual(before)
  })

  it('forgets the marks it drew', async () => {
    const one = await open({
      problems: [{ kind: 'unknown', card: 0, template: null, field: '', text: 'Odd' }],
    })
    const before = one.tab.data.marks.value
    one.tab.file.close(one.id)
    await settle()

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')
    await settle()

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    expect(state.data.marks.value.at.size).toBe(1)
    expect(state.data.marks.value).not.toBe(before)
  })
})

describe('what the window asks of a deck tab', () => {
  it('is that of the file it remains at', async () => {
    const one = await open()

    expect(one.decks.kind.getOpenTab?.(one.tab)).toStrictEqual({ path: 'Animals.md' })
    expect(one.decks.kind.getTarget?.(one.tab)).toStrictEqual({
      path: 'Animals.md',
      title: 'Animals',
    })
  })

  it('is asking while the file moved past what the deck holds, and not otherwise', async () => {
    const one = await open({ isChanged: true })
    expect(one.decks.kind.isAsking?.(one.tab)).toBe(false)

    one.tab.actions.addCard('Animal', [], null)
    await one.decks.store.flush()

    expect(one.decks.kind.isAsking?.(one.tab)).toBe(true)
  })

  it('writes what is unwritten out when requested to, and answers once it is', async () => {
    const one = await open()
    one.tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)

    await one.decks.kind.flushPending?.(one.tab)

    expect(one.written).toStrictEqual(['Animals.md Llama, Alpaca, Vicuña'])
  })

  it('is written out with the other open files when the window quits', async () => {
    const one = await open()
    one.tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)

    await one.buffers.flush()

    expect(one.written).toStrictEqual(['Animals.md Llama, Alpaca, Vicuña'])
  })

  it('makes a deck of the name given, in the folder given', async () => {
    const one = await open()

    expect(await one.decks.kind.createFile?.('zoology', 'Animals')).toStrictEqual({
      ok: true,
      value: { path: 'Animals.md' },
    })
  })
})
