/**
 * What a deck tab holds, tested without a screen: what it opens, what it asks of the window, and what it
 * is scheduled by.
 */
import { describe, expect, it, vi } from 'vitest'
import { asValue } from '@numen/plugin-sdk'
import { loadFile } from '../../../fixtures/bufferRecorder'
import type { DeckTabState } from '../../../lib/tabs'
import { t } from '../../../lib/t'
import { CARDS, getCardName, openDeck, openUnreadDeck, settle } from '../../fixtures/deckTab'
import { DECK } from './useDeckTabs'

const reopen = async (one: Awaited<ReturnType<typeof openDeck>>, path = 'Animals.md') => {
  const id = await one.windowTabs.openTab(DECK, path)
  const buffer = one.buffers.getLast()
  await loadFile(buffer)
  await settle()
  return { id, buffer, tab: one.windowTabs.getTabState<DeckTabState>(id) as DeckTabState }
}

describe('a deck opened', () => {
  it('opens the file at the requested path', async () => {
    const { tab, buffers } = await openUnreadDeck({}, 'decks/Animals.md')

    expect(buffers.opened).toHaveLength(1)
    expect(tab.data.buffer.value.path).toBe('decks/Animals.md')
  })

  it('is called what its file is called, and by its title once the file is read', async () => {
    const { decks, tab, buffer } = await openUnreadDeck()
    expect(decks.kind.getTitle?.(tab)).toBe('Animals.md')

    await loadFile(buffer)

    expect(decks.kind.getTitle?.(tab)).toBe('Animals')
  })

  it('offers every card model the vault holds as a cut', async () => {
    const { tab } = await openDeck()

    expect(tab.data.cardModels.value).toStrictEqual([
      { name: 'Animal', fields: ['Name', 'Height'] },
    ])
  })

  it('draws each card under the card model its wikilink reached', async () => {
    const { tab } = await openDeck()

    expect(tab.data.deckCards.value.map((card) => card.cardModel)).toStrictEqual([
      'Animal',
      'Animal',
    ])
  })

  it('is one tab per file, so the same deck requested for twice is the tab it has', async () => {
    const { windowTabs, id, buffers } = await openDeck()

    const again = await windowTabs.openTab(DECK, 'Animals.md')

    expect(again).toBe(id)
    expect(buffers.opened).toHaveLength(1)
  })

  it('is the target and the open tab at its path', async () => {
    const { decks, tab } = await openDeck()

    expect(decks.kind.getTarget?.(tab)).toStrictEqual({ path: 'Animals.md', title: 'Animals' })
    expect(decks.kind.getOpenTab?.(tab)).toStrictEqual({ path: 'Animals.md' })
  })

  it('repeats a failed listing when it becomes visible', async () => {
    const { core, decks, tab } = await openDeck()
    const cardModels = vi.spyOn(core, 'cardModels').mockRejectedValueOnce(new Error('down'))
    await decks.refresh()

    decks.kind.onShow?.(tab, 'tab-1')
    await settle()
    decks.kind.onShow?.(tab, 'tab-1')
    await settle()

    expect(cardModels).toHaveBeenCalledTimes(2)
  })
})

describe('a card written in a deck', () => {
  it('remains in the deck of the tab and is recorded as an edit', async () => {
    const { tab, buffer } = await openDeck()
    const [llama] = tab.data.deck.value.cards

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)

    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca', 'Vicuña'])
    expect(tab.data.deck.value.cards[0]).toBe(llama)
    expect(buffer.requests).toStrictEqual(['recordEdit'])
  })

  it('is placed under where the vault files the card model it was cut by', async () => {
    const { tab } = await openDeck()

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.deck.value.cards.at(-1)?.cardModelPath).toBe('Animal.md')
  })
})

describe('a section of a deck', () => {
  it('takes the name it was given', async () => {
    const { tab } = await openDeck({ sections: [{ name: 'Roots', preamble: '' }] })

    tab.actions.renameSection(tab.data.sections.value[0]?.id ?? '', 'Roots and shoots')

    expect(tab.data.sections.value.map((section) => section.name)).toStrictEqual([
      'Roots and shoots',
    ])
  })

  it('removes its heading and nothing else when it is removed', async () => {
    const { tab } = await openDeck({
      sections: [{ name: 'Roots', preamble: '' }],
      cards: CARDS.map((card) => ({ ...card, sectionIndex: 0 })),
    })
    const roots = tab.data.sections.value[0]?.id ?? ''
    expect(tab.data.deckCards.value.map((card) => card.section)).toStrictEqual([roots, roots])

    tab.actions.removeSection(roots)

    expect(tab.data.sections.value).toStrictEqual([])
    expect(tab.data.deckCards.value.map((card) => card.section)).toStrictEqual([null, null])
  })
})

describe('the mark of a deck tab', () => {
  it.each([
    ['loading', undefined],
    ['clean', undefined],
    ['unsaved', 'unsaved'],
    ['saving', 'unsaved'],
    ['stuck', undefined],
    ['gone', 'gone'],
  ] as const)('of a %s file is %s', async (status, mark) => {
    const { decks, tab, buffer } = await openDeck()

    buffer.setState({ status })

    expect(decks.kind.getMark?.(tab)).toBe(mark)
  })
})

describe('what a deck tab asks of the window', () => {
  it('is to keep the text of the tab, to take the file and to write', async () => {
    const { decks, tab, buffer } = await openDeck()

    tab.file.keepMine()
    tab.file.takeFile()
    await decks.kind.flushPending?.(tab)

    expect(buffer.requests).toStrictEqual(['keep', 'take', 'flush'])
  })

  it('is an answer about the unsaved text of a removed file, and about nothing else', async () => {
    const { decks, tab, buffer } = await openDeck()
    const isAskingAt = (status: 'stuck' | 'gone', hasUnsavedText: boolean) => {
      buffer.setState({ status, hasUnsavedText })
      return decks.kind.isAsking?.(tab)
    }

    expect(isAskingAt('gone', true)).toBe(true)
    expect(isAskingAt('gone', false)).toBe(false)
    expect(isAskingAt('stuck', true)).toBe(false)
  })

  it('is a new deck under the name and in the folder it was given', async () => {
    const { core, decks } = await openDeck()
    const createDeck = vi.spyOn(core, 'createDeck')

    expect(await decks.kind.createFile?.('zoology', 'Animals')).toStrictEqual(
      asValue({ path: 'Animals.md' }),
    )
    expect(createDeck).toHaveBeenCalledExactlyOnceWith('Animals', 'zoology')
  })
})

describe('a deck renamed under the window', () => {
  it('is the tab it has when it is requested for at the name it now carries', async () => {
    const { windowTabs, buffers, buffer, id } = await openDeck()

    buffer.setState({ path: 'Beasts.md' })

    expect(await windowTabs.openTab(DECK, 'Beasts.md')).toBe(id)
    expect(buffers.opened).toHaveLength(1)
  })

  it('keeps its title and its marks until the file is read under its new name', async () => {
    const problem = { kind: 'unknown', card: 1, template: null, field: '', text: 'Odd' } as const
    const { decks, tab, buffer } = await openDeck({ problems: [problem] })

    buffer.setState({ path: 'Beasts.md' })

    expect(decks.kind.getTarget?.(tab)).toStrictEqual({ path: 'Beasts.md', title: 'Animals' })
    expect(tab.data.marks.value.at.size).toBe(1)
  })
})

describe('a deck tab closed', () => {
  it('goes where the window closed its file', async () => {
    const { windowTabs, id, buffer } = await openDeck()

    expect(await windowTabs.requestClose(id)).toBe(true)

    expect(buffer.requests).toStrictEqual(['close'])
    expect(windowTabs.each(DECK)).toHaveLength(0)
  })

  it('stays, still the tab of its file, where the window kept the file open', async () => {
    const { windowTabs, buffers, buffer, id } = await openDeck()
    buffer.setCloseAnswer(false)
    buffer.setState({ path: 'Beasts.md' })

    expect(await windowTabs.requestClose(id)).toBe(false)

    expect(await windowTabs.openTab(DECK, 'Beasts.md')).toBe(id)
    expect(buffers.opened).toHaveLength(1)
  })

  it('releases its file without writing it where the file was moved to the trash', async () => {
    const { decks, tab, id, buffer, core } = await openDeck()
    const cardModels = vi.spyOn(core, 'cardModels')

    decks.kind.onDiscard?.(tab, id)
    await decks.refresh()

    expect(buffer.requests).toStrictEqual(['discard'])
    expect(cardModels).not.toHaveBeenCalled()
  })

  it('leaves the tab opened again in its place as the tab of the file', async () => {
    const { decks, tab, id, buffers } = await openDeck()
    const again = decks.kind.open?.('Animals.md', id)
    buffers.getLast().setState({ path: 'Beasts.md' })

    await decks.kind.onClose?.(tab, id)

    expect(again).not.toBe(tab)
    expect(decks.kind.getIdentity?.('Beasts.md')).toBe('Animals.md')
  })

  it('is read afresh where the deck is opened again', async () => {
    const problem = { kind: 'unknown', card: 0, template: null, field: '', text: 'Odd' } as const
    const cards = CARDS.map((card) => ({ ...card, cardId: '' }))
    const one = await openDeck({ cards, problems: [problem] })
    const { deck, marks } = one.tab.data
    await one.windowTabs.requestClose(one.id)

    const { tab } = await reopen(one)

    const ids = tab.data.deck.value.cards.map((card) => card.id)
    expect(ids).toHaveLength(2)
    expect(ids).not.toStrictEqual(deck.value.cards.map((card) => card.id))
    expect(tab.data.marks.value.at.size).toBe(1)
    expect(tab.data.marks.value).not.toBe(marks.value)
  })

  it('forgets the preset its deck was scheduled by', async () => {
    const one = await openDeck({ by: 'Sanskrit.md' })
    expect(one.tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
    await one.windowTabs.requestClose(one.id)
    one.presets.getDeckPreset = () => new Promise(() => undefined)

    const { tab } = await reopen(one)

    expect(tab.schedule.scheduled.value.path).toBe('')
  })

  it('forgets what came of the preset it chose', async () => {
    const one = await openDeck({ notScheduled: 'unreadable' })
    one.tab.schedule.setSchedule('Sanskrit.md')
    await settle()
    expect(one.tab.schedule.scheduled.value.errorMessage).toBe(t('deck.notScheduled'))
    await one.windowTabs.requestClose(one.id)

    const { tab } = await reopen(one)

    expect(tab.schedule.scheduled.value.errorMessage).toBe('')
  })
})

describe('two deck tabs', () => {
  it('have a title, a schedule and marks each', async () => {
    const one = await openDeck()
    one.tab.schedule.setSchedule('Sanskrit.md')
    await settle()
    one.presets.getDeckPreset = () => new Promise(() => undefined)

    const { tab } = await reopen(one, 'Beasts.md')

    expect(tab.schedule.scheduled.value.path).toBe('')
    expect(one.tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
    await one.windowTabs.requestClose(one.id)
    expect(one.decks.kind.getTarget?.(tab)).toStrictEqual({ path: 'Beasts.md', title: 'Animals' })
  })
})

describe('the preset a deck is scheduled by', () => {
  it('is written after the unsaved text, over the version of the file the tab knows', async () => {
    const { tab, buffer, attached } = await openDeck()

    tab.schedule.setSchedule('Sanskrit.md')
    await settle()

    expect(buffer.requests).toStrictEqual(['flush'])
    expect(attached).toStrictEqual([
      { deck: 'Animals.md', preset: 'Sanskrit.md', seen: 'version 1' },
    ])
    expect(tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
  })
})

describe('the vault changing under the decks', () => {
  it('has the card models, the presets and the schedule of every open deck read again', async () => {
    const { core, presets, decks } = await openDeck()
    const cardModels = vi.spyOn(core, 'cardModels')
    const list = vi.spyOn(presets, 'list')
    const getDeckPreset = vi.spyOn(presets, 'getDeckPreset')

    await decks.refresh()

    expect(cardModels).toHaveBeenCalledTimes(1)
    expect(list).toHaveBeenCalledTimes(1)
    expect(getDeckPreset).toHaveBeenCalledExactlyOnceWith('Animals.md')
  })

  it('has nothing read while no deck is open', async () => {
    const { core, decks, windowTabs, id } = await openDeck()
    await windowTabs.requestClose(id)
    const cardModels = vi.spyOn(core, 'cardModels')

    await decks.refresh()

    expect(cardModels).not.toHaveBeenCalled()
  })
})
