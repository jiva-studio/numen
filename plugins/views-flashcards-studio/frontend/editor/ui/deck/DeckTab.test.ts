/**
 * A rendered deck tab: where a mark is placed, and what a gesture in the grid
 * affects.
 *
 * A problem with a card is rendered inside that card's tile, so these tests
 * query the tile and not the tab.
 */
// @vitest-environment jsdom
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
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
import { createMockTabWindow } from '@numen/plugin-sdk/testing'
import { createBufferRecorder, loadFile, writeFile } from '../../../fixtures/bufferRecorder'
import { DECK } from '../../../card-files'
import DeckTab from './DeckTab.vue'
import { useDeckTabs } from '../../../card-files'
import { t } from '../../../lib/t'
import type { ErrorCode, Cards, VaultCard, DeckProblem } from '../../../types'
import type { DeckTabState } from '../../../lib/tabs'

/** A preset that schedules, which is what every preset here is. */
const SCHEDULING = { stops: StopReason.NOTHING, stopsOn: StopReason.NOTHING } satisfies Pick<
  Preset,
  'stops' | 'stopsOn'
>

const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

// Each tab is rendered into the page, so the previous tab is unmounted before
// the next one is mounted: a mark is teleported to the tile that a selector
// finds in the whole page.
enableAutoUnmount(afterEach)

afterEach(() => {
  // A menu is drawn at the end of the document, so one left open would stand
  // there while the next test looks for its own.
  document.body.innerHTML = ''
})

const CARDS: readonly VaultCard[] = [
  {
    cardId: 'k7m2xq9fzp',
    sectionIndex: 0,
    heading: 'Llama',
    cardModelLink: 'Animal',
    cardModelPath: 'Animal.md',
    preamble: '',
    values: [
      { field: 'Name', text: 'Llama' },
      { field: 'Height', text: '45"' },
    ],
  },
  {
    cardId: '3n8vr4tqch',
    sectionIndex: 0,
    heading: '',
    cardModelLink: 'Animal',
    cardModelPath: 'Animal.md',
    preamble: '',
    values: [],
  },
]

const SECTIONS = [{ name: 'Roots', preamble: '' }]

const mountDeck = async (
  problems: readonly DeckProblem[] = [],
  schedule: {
    presets?: readonly PresetChoice[]
    by?: string
    saying?: string
    notScheduled?: ErrorCode
  } = {},
  /** The read of the deck, where a test needs one other than the deck above. */
  readDeck?: Cards['readDeck'],
  writeDeck: Cards['writeDeck'] = async () => asValue({ at: 'written' }),
) => {
  const core: Cards = {
    cardModels: async () => ({
      cardModels: [{ path: 'Animal.md', title: 'Animal', fields: ['Name', 'Height'] }],
      total: 1,
    }),
    createDeck: async (title) => ({ ok: true, value: { path: `${title}.md` } }),
    createCardModel: async (title) => ({ ok: true, value: { path: `${title}.md` } }),
    renameField: async () => asValue({ decks: [], cards: 0, notWritten: [], at: '' }),
    readDeck:
      readDeck ??
      (async (path) =>
        asValue({
          deck: {
            path,
            title: 'Animals',
            preamble: '',
            cards: CARDS,
            sections: SECTIONS,
            tail: '',
            problems,
          },
          at: 'read',
        })),
    writeDeck,
    readCardModel: async () => asFailure('notFound' as const),
    writeCardModel: async () => asValue({ at: '' }),
  }

  /** Which preset the deck names, as the vault answers it. */
  let presetPath = schedule.by ?? ''
  /** Every deck assigned to a preset, as requested by the tab. */
  const appliedPresets: string[] = []

  const presets: Presets = {
    read: async (path) =>
      asValue({
        preset: { path, title: '', settings: DEFAULTS, problems: [], ...SCHEDULING },
        at: '',
        version: 1n,
        bounds: NO_BOUNDS,
      }),
    list: async () =>
      schedule.presets ?? [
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
          problems: schedule.saying ? [schedule.saying] : [],
          ...SCHEDULING,
        },
        at: '',
        version: 1n,
        bounds: NO_BOUNDS,
      }),
    scheduleDeck: async (_deck, preset) => {
      appliedPresets.push(preset)
      if (schedule.notScheduled) return asFailure(schedule.notScheduled)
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

  const windowTabs = createMockTabWindow()
  const buffers = createBufferRecorder()
  const decks = useDeckTabs(core, presets, {
    buffers: buffers.host,
    component: DeckTab,
  })
  windowTabs.register(decks.kind)
  const id = await windowTabs.openTab(DECK, 'Animals.md')
  const buffer = buffers.getLast()
  // A read that never answers leaves the tab as it opened.
  await Promise.race([loadFile(buffer), settle()])
  const tab = windowTabs.getTabState<DeckTabState>(id) as DeckTabState
  // A mark is teleported into the tile it is about, so the grid has to stand in
  // the document for the tile to be found.
  const window = mount(DeckTab, { props: { state: tab }, attachTo: document.body })
  await settle()
  return { window, tab, buffer, appliedPresets }
}

const getTile = (window: Awaited<ReturnType<typeof mountDeck>>['window'], card: string) =>
  window.find(`[data-card="${card}"]`)

const withoutCardModel: DeckProblem = {
  kind: 'cardWithoutACardModel',
  card: 1,
  template: null,
  field: '',
  text: 'a card under no card model',
}

const findAddSection = (window: ReturnType<typeof mount>) =>
  window.findAll('button').find((one) => one.text() === 'Add a section')

describe('a deck whose file is being read', () => {
  it('takes no gesture until the file is read', async () => {
    // The read never answers.
    const { window } = await mountDeck([], {}, () => new Promise(() => undefined))

    expect(findAddSection(window)?.element.matches(':disabled')).toBe(true)
  })

  it('takes no gesture where the read failed', async () => {
    const { window } = await mountDeck([], {}, async () =>
      asFailure({ code: 'notADeck' as const, bound: 0 }),
    )

    expect(findAddSection(window)?.element.matches(':disabled')).toBe(true)
  })

  it('takes gestures once the file is read', async () => {
    const { window } = await mountDeck()

    expect(findAddSection(window)?.element.matches(':disabled')).toBe(false)
  })
})

describe('a deck drawn', () => {
  it('draws a tile for every card the vault read', async () => {
    const { window } = await mountDeck()

    expect(window.findAll('[data-card]')).toHaveLength(2)
  })

  it('writes a card cut by the card model that was chosen', async () => {
    const { window, tab } = await mountDeck()

    // The plus button of the last section, so the new card is last of all.
    await window.findAll('[data-plus]').at(-1)!.find('button').trigger('click')
    await window.find('[data-cut="Animal"]').trigger('click')

    expect(tab.data.deck.value.cards.length).toBe(3)
    expect(tab.data.deck.value.cards.at(-1)?.cardModelLink).toBe('Animal')
    expect(tab.data.deck.value.cards.at(-1)?.values).toStrictEqual([
      { field: 'Name', text: '' },
      { field: 'Height', text: '' },
    ])
  })

  it('makes a section at the end of the deck', async () => {
    const { window, tab } = await mountDeck()

    await window.get('[data-add-section]').trigger('click')

    expect(tab.data.sections.value.map((section) => section.name)).toStrictEqual([
      'Roots',
      'Section 1',
    ])
  })
})

describe('a mark on a tile', () => {
  it('is drawn inside the tile of the card it was read against', async () => {
    const { window, tab } = await mountDeck([withoutCardModel])
    const second = tab.data.deck.value.cards[1]?.id ?? ''

    expect(getTile(window, second).find('[data-wrong]').text()).toBe('a card under no card model')
  })

  it('goes when the card it stood on is taken out of the deck', async () => {
    const { window, tab } = await mountDeck([withoutCardModel])
    const second = tab.data.deck.value.cards[1]?.id ?? ''

    tab.actions.removeCard(second)
    await settle()

    expect(window.findAll('[data-wrong]')).toHaveLength(0)
  })

  it('remains with the card and not with its place, so removing another leaves it', async () => {
    const { window, tab } = await mountDeck([withoutCardModel])
    const first = tab.data.deck.value.cards[0]?.id ?? ''
    const second = tab.data.deck.value.cards[1]?.id ?? ''

    tab.actions.removeCard(first)
    await settle()

    expect(getTile(window, second).find('[data-wrong]').text()).toBe('a card under no card model')
  })
})

describe('what is wrong with the file itself', () => {
  it('is drawn above the grid, standing on no tile', async () => {
    const { window } = await mountDeck([
      { kind: 'unknown', card: null, template: null, field: '', text: 'the whole file' },
    ])

    expect(window.find(`[aria-label="${t('file.problems')}"]`).text()).toBe('the whole file')
    expect(window.findAll('[data-wrong]')).toHaveLength(0)
  })

  it('is drawn nowhere where every problem relies on a card', async () => {
    const { window } = await mountDeck([withoutCardModel])

    expect(window.find(`[aria-label="${t('file.problems')}"]`).exists()).toBe(false)
  })
})

describe('a gesture in the grid', () => {
  it('writes into the card the box belongs to', async () => {
    const { window, tab } = await mountDeck()
    const first = tab.data.deck.value.cards[0]?.id ?? ''
    const box = getTile(window, first).find('[data-value="Name"]')

    await box.setValue('Vicuña')

    expect(tab.data.deck.value.cards[0]?.values[0]).toStrictEqual({ field: 'Name', text: 'Vicuña' })
  })

  it('renames the section the box belongs to', async () => {
    const { window, tab } = await mountDeck()
    const roots = tab.data.sections.value[0]?.id ?? ''
    const box = window.get(`[data-section-head="${roots}"]`).get('input')

    await box.setValue('Roots and shoots')
    await box.trigger('change')

    expect(tab.data.sections.value[0]?.name).toBe('Roots and shoots')
  })

  it('takes a section away, and leaves the cards that stood under it', async () => {
    const { window, tab } = await mountDeck()
    const roots = tab.data.sections.value[0]?.id ?? ''

    await window.get(`[data-section-head="${roots}"]`).get('.remove-button').trigger('click')

    expect(tab.data.sections.value).toStrictEqual([])
    expect(window.findAll('[data-card]')).toHaveLength(2)
  })
})

describe('the message about a removed file', () => {
  it('is not drawn while the file is in the vault', async () => {
    const { window } = await mountDeck()

    expect(window.text()).not.toContain(t('file.gone'))
  })

  it('offers to recreate the file, and asks the window for it', async () => {
    const { window, buffer } = await mountDeck()
    buffer.setState({ status: 'gone' })
    await window.vm.$nextTick()
    const notice = window.get('[role="status"]')
    expect(notice.text()).toContain(t('file.gone'))
    expect(notice.text()).not.toContain(t('file.takeDisk'))

    await notice.get('button').trigger('click')

    expect(notice.get('button').text()).toBe(t('file.recreate'))
    expect(buffer.requests).toStrictEqual(['keep'])
  })

  it('offers the version on disk too while the text of the tab is not saved', async () => {
    const { window, buffer } = await mountDeck()

    buffer.setState({ status: 'gone', hasUnsavedText: true })
    await window.vm.$nextTick()

    const offers = window.findAll('[role="status"] button').map((one) => one.text())
    expect(offers).toStrictEqual([t('file.recreate'), t('file.takeDisk')])
  })
})

describe('a deck that could not be saved', () => {
  it('says why, and asks the window for the version on disk when the person takes it', async () => {
    const { window, buffer } = await mountDeck([], {}, undefined, async () =>
      asFailure({ code: 'deckTooLarge' as const, bound: 10 }),
    )
    await writeFile(buffer, 'read')
    buffer.setState({ status: 'stuck', error: 'tooLarge', hasUnsavedText: true })
    await window.vm.$nextTick()
    const alert = window.get('[role="alert"]')
    expect(alert.text()).toContain(t('deck.tooLarge', { bytes: 10 }))

    await alert.get('button').trigger('click')

    expect(alert.get('button').text()).toBe(t('file.takeDisk'))
    expect(buffer.requests).toStrictEqual(['take'])
  })
})

describe('a new version of the file', () => {
  it('waits for a section name that is not entered yet', async () => {
    const { window, buffer } = await mountDeck()
    const box = window.get('[data-section-head]').get('input')

    await box.setValue('Roots and sho')
    expect(buffer.editor.canReplaceText()).toBe(false)

    await box.trigger('keydown', { key: 'Enter' })
    expect(buffer.editor.canReplaceText()).toBe(true)
  })

  it('waits for nothing while a value is typed, since every key is an edit', async () => {
    const { window, buffer } = await mountDeck()

    await window.get('[data-value="Name"]').setValue('Vicuña')

    expect(buffer.editor.canReplaceText()).toBe(true)
    expect(buffer.requests).toStrictEqual(['recordEdit'])
  })

  it('waits for nothing once the tab is no longer drawn', async () => {
    const { window, buffer } = await mountDeck()
    await window.get('[data-value="Name"]').trigger('compositionstart')
    expect(buffer.editor.canReplaceText()).toBe(false)

    window.unmount()

    expect(buffer.editor.canReplaceText()).toBe(true)
  })
})

describe('the preset a deck is scheduled by', () => {
  it('relies on a line at the top of the deck, saying which one is in force', async () => {
    const { window } = await mountDeck([], { by: 'Sanskrit.md' })

    const line = window.get('.deck-tab__scheduled')
    expect(line.text()).toContain(t('deck.scheduledBy'))
    expect(line.get('.deck-tab__choice').text()).toContain('Sanskrit')
  })

  it('says the defaults for a deck naming no preset', async () => {
    const { window } = await mountDeck()

    expect(window.get('.deck-tab__choice').text()).toContain(t('preset.defaults'))
  })

  it('offers the defaults and every preset the vault holds', async () => {
    const { window } = await mountDeck([], { by: 'Sanskrit.md' })
    const line = window.get('.deck-tab__choice')
    expect(line.attributes('aria-haspopup')).toBe('menu')
    expect(document.body.querySelectorAll('.menu__item')).toHaveLength(0)

    await line.trigger('click')

    const proposed = [...document.body.querySelectorAll('.menu__item')].map(
      (one) => one.textContent?.trim() ?? '',
    )
    expect(proposed).toStrictEqual([t('preset.defaults'), 'Sanskrit', 'Slow.md'])
  })

  it('marks the preset in force among the ones offered', async () => {
    const { window } = await mountDeck([], { by: 'Sanskrit.md' })
    await window.get('.deck-tab__choice').trigger('click')

    const checked = [...document.body.querySelectorAll('.menu__item')].filter(
      (one) => one.getAttribute('aria-checked') === 'true',
    )
    expect(checked.map((one) => one.textContent?.trim())).toStrictEqual(['Sanskrit'])
  })

  it('puts the deck on the preset that was chosen, and says it afterwards', async () => {
    const { window, appliedPresets } = await mountDeck()
    await window.get('.deck-tab__choice').trigger('click')
    const selected = [...document.body.querySelectorAll<HTMLElement>('.menu__item')].find(
      (one) => one.textContent?.trim() === 'Sanskrit',
    )

    selected?.click()
    await settle()
    await window.vm.$nextTick()

    expect(appliedPresets).toStrictEqual(['Sanskrit.md'])
    expect(window.get('.deck-tab__choice').text()).toContain('Sanskrit')
  })

  it('takes the deck back to the defaults', async () => {
    const { window, appliedPresets } = await mountDeck([], { by: 'Sanskrit.md' })
    await window.get('.deck-tab__choice').trigger('click')
    const selected = [...document.body.querySelectorAll<HTMLElement>('.menu__item')].find(
      (one) => one.textContent?.trim() === t('preset.defaults'),
    )

    selected?.click()
    await settle()
    await window.vm.$nextTick()

    expect(appliedPresets).toStrictEqual([''])
    expect(window.get('.deck-tab__choice').text()).toContain(t('preset.defaults'))
  })

  it('says on the line what the deck names and the vault does not hold', async () => {
    const { window } = await mountDeck([], {
      saying: 'Sanskrit reaches no note, and the defaults stand',
    })

    expect(window.get('.deck-tab__scheduled').text()).toContain('reaches no note')
    expect(window.get('.deck-tab__choice').text()).toContain(t('preset.defaults'))
  })

  it('says on the line that a choice was not written', async () => {
    const { window } = await mountDeck([], { notScheduled: 'notAPreset' })
    await window.get('.deck-tab__choice').trigger('click')
    const selected = [...document.body.querySelectorAll<HTMLElement>('.menu__item')].find(
      (one) => one.textContent?.trim() === 'Sanskrit',
    )

    selected?.click()
    await settle()
    await window.vm.$nextTick()

    expect(window.get('.deck-tab__scheduled').text()).toContain(t('deck.notScheduled'))
  })

  it('closes its menu on Escape and writes nothing', async () => {
    const { window, appliedPresets } = await mountDeck([], { by: 'Sanskrit.md' })
    await window.get('.deck-tab__choice').trigger('click')
    expect(document.body.querySelectorAll('.menu__item')).not.toHaveLength(0)

    window.element.ownerDocument.defaultView?.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape' }),
    )
    await window.vm.$nextTick()

    expect(document.body.querySelectorAll('.menu__item')).toHaveLength(0)
    expect(window.get('.deck-tab__choice').text()).toContain('Sanskrit')
    expect(appliedPresets).toStrictEqual([])
  })
})
