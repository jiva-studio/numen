import { describe, expect, it } from 'vitest'
import type { DeckTabState } from '../../../lib/tabs'
import { WORDS as words } from '../../../words'
import { CARDS, openDeck, settle } from '../../fixtures/deckTab'
import { DECK } from './kind'

describe('the preset a deck is scheduled by', () => {
  it('writes the unsaved deck changes before it writes the preset', async () => {
    const { tab, attached, written: savedFiles } = await openDeck()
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
    const { tab, getReadCount } = await openDeck()
    const was = getReadCount()

    tab.schedule.setSchedule('Sanskrit.md')
    await settle()

    expect(getReadCount()).toBeGreaterThan(was)
    expect(tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
  })
})

describe('a deck the vault rejected', () => {
  it('draws no mark, since nothing was read to mark', async () => {
    const { tab } = await openDeck({ error: 'notADeck' })

    expect(tab.data.marks.value.fields.size).toBe(0)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })

  it('fails under the code the vault gave', async () => {
    const { tab } = await openDeck({ error: 'deckTooLarge', bound: 10 })

    expect(tab.data.note.value.error).toBe('tooLarge')
  })

  it('fails as not a deck where the code names no error', async () => {
    const { tab } = await openDeck({ error: 'changed' })

    expect(tab.data.note.value.error).toBe('notANote')
  })
})

describe('a card standing in a deck that was turned', () => {
  it('is the card it was before the turn', async () => {
    const { tab } = await openDeck()
    const llama = tab.data.deck.value.cards[0]

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.deck.value.cards[0]).toBe(llama)
  })
})

describe('a deck tab closed', () => {
  it('goes from the window, with the transcript about its file', async () => {
    const one = await openDeck()

    await one.windowTabs.requestClose(one.id)

    expect(one.windowTabs.each(DECK)).toHaveLength(0)
    expect(one.decks.getTitle('Animals.md')).toBe('Animals.md')
  })

  it('forgets the transcript about its file while a tab at another file stays', async () => {
    const one = await openDeck()
    await one.windowTabs.openTab(DECK, 'Beasts.md')
    await settle()

    await one.windowTabs.requestClose(one.id)

    expect(one.decks.getTitle('Animals.md')).toBe('Animals.md')
    expect(one.decks.getTitle('Beasts.md')).toBe('Animals')
  })

  it('stays with the edits of a removed file', async () => {
    const one = await openDeck({ isRemoved: true })
    one.tab.actions.addCard('Animal', [], null)
    await one.decks.store.flushPending(one.tab.id)

    await one.windowTabs.requestClose(one.id)

    expect(one.windowTabs.each(DECK)).toHaveLength(1)
    expect(one.decks.getTitle('Animals.md')).toBe('Animals')
  })

  it('stays with its edits and the error while they cannot be written', async () => {
    const one = await openDeck({ wrote: 'deckTooLarge' })
    one.tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

    await one.windowTabs.requestClose(one.id)

    expect(one.windowTabs.each(DECK)).toHaveLength(1)
    expect(await one.windowTabs.requestClose(one.id)).toBe(false)
    expect(one.windowTabs.each(DECK)).toHaveLength(1)
    expect(one.tab.data.note.value).toMatchObject({ state: 'error', error: 'tooLarge' })
    expect(one.tab.data.errorMessage.value).not.toBe('')
    expect(one.tab.data.note.value.body).toContain('Vicuña')
  })

  it('writes its edits before the tab closes', async () => {
    const one = await openDeck()
    one.tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

    await one.windowTabs.requestClose(one.id)

    expect(one.written).toStrictEqual(['Animals.md Vicuña, Alpaca'])
    expect(one.windowTabs.each(DECK)).toHaveLength(0)
  })

  it('closes after its unsaved edits are given up for the version on disk', async () => {
    const one = await openDeck({ wrote: 'deckTooLarge' })
    one.tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')
    await one.windowTabs.requestClose(one.id)

    one.tab.file.takeFile()

    expect(one.tab.data.note.value.body).not.toContain('Vicuña')
    expect(await one.windowTabs.requestClose(one.id)).toBe(true)
  })

  it('writes nothing where its file was moved to the trash', async () => {
    const one = await openDeck()
    one.tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Vicuña')

    one.decks.kind.onDiscard?.(one.tab, one.id)
    await settle()

    expect(one.written).toStrictEqual([])
    expect(one.decks.store.getOpenIds()).toStrictEqual([])
    expect(one.decks.getTitle('Animals.md')).toBe('Animals.md')
  })

  it('keeps the transcript about a file another tab still remains at', async () => {
    const one = await openDeck()
    await one.windowTabs.openTab(DECK, 'Beasts.md')
    await settle()
    one.decks.applyPathChanges(['Animals.md'], [{ from: 'Beasts.md', to: 'Animals.md' }])
    await settle()
    expect(one.decks.store.getPath('deck:Beasts.md')).toBe('Animals.md')

    await one.windowTabs.requestClose(one.id)

    expect(one.decks.getTitle('Animals.md')).toBe('Animals')
  })

  it('forgets the preset its file was scheduled by', async () => {
    const one = await openDeck({ by: 'Sanskrit.md' })
    expect(one.tab.schedule.scheduled.value.path).toBe('Sanskrit.md')
    await one.windowTabs.requestClose(one.id)
    one.presets.getDeckPreset = () => new Promise(() => undefined)

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    expect(state.schedule.scheduled.value.path).toBe('')
  })

  it('drops what it received about the preset it chose', async () => {
    const one = await openDeck({ notScheduled: 'unreadable' })
    one.tab.schedule.setSchedule('Sanskrit.md')
    await settle()
    expect(one.tab.schedule.scheduled.value.errorMessage).toBe(words.notScheduled)
    await one.windowTabs.requestClose(one.id)

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')
    await settle()

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    expect(state.schedule.scheduled.value.errorMessage).toBe('')
  })

  it('forgets the deck it drew, so the file is read again under new identities', async () => {
    const unmarked = CARDS.map((one) => ({ ...one, cardId: '' }))
    const one = await openDeck({ cards: unmarked })
    const before = one.tab.data.deck.value.cards.map((card) => card.id)
    await one.windowTabs.requestClose(one.id)

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')
    await settle()

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    const after = state.data.deck.value.cards.map((card) => card.id)
    expect(after).toHaveLength(2)
    expect(after).not.toStrictEqual(before)
  })

  it('forgets the marks it drew', async () => {
    const one = await openDeck({
      problems: [{ kind: 'unknown', card: 0, template: null, field: '', text: 'Odd' }],
    })
    const before = one.tab.data.marks.value
    await one.windowTabs.requestClose(one.id)

    const again = await one.windowTabs.openTab(DECK, 'Animals.md')
    await settle()

    const state = one.windowTabs.getTabState<DeckTabState>(again) as DeckTabState
    expect(state.data.marks.value.at.size).toBe(1)
    expect(state.data.marks.value).not.toBe(before)
  })
})

describe('what the window asks of a deck tab', () => {
  it('is asking while it has the edits of a removed file, and not otherwise', async () => {
    const one = await openDeck({ isRemoved: true })
    expect(one.decks.kind.isAsking?.(one.tab)).toBe(false)

    one.tab.actions.addCard('Animal', [], null)
    await one.decks.store.flushPending(one.tab.id)

    expect(one.decks.kind.isAsking?.(one.tab)).toBe(true)
  })

  it('is written out with the other open files when the window quits', async () => {
    const one = await openDeck()
    one.tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)

    await one.buffers.flush()

    expect(one.written).toStrictEqual(['Animals.md Llama, Alpaca, Vicuña'])
  })
})
