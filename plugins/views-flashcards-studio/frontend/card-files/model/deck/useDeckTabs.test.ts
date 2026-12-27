/**
 * What a deck tab holds, tested without a screen: what it reads, what it writes
 * back, and its behavior when the file changed after it was read.
 */
import { describe, expect, it } from 'vitest'
import type { DeckTabState } from '../../../lib/tabs'
import type { DeckProblem } from '../../../types'
import { WORDS as words } from '../../../words'
import { getCardName, openDeck, settle } from '../../fixtures/deckTab'
import { DECK } from './kind'

describe('a deck opened', () => {
  it('draws the cards the vault read, in the order the file had them', async () => {
    const { tab } = await openDeck()

    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca'])
  })

  it('is called what the file is called', async () => {
    const { decks, id, windowTabs } = await openDeck()

    expect(decks.kind.getTitle?.(windowTabs.getTabState<DeckTabState>(id) as DeckTabState)).toBe(
      'Animals',
    )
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
    const { windowTabs, id } = await openDeck()

    const again = await windowTabs.openTab(DECK, 'Animals.md')

    expect(again).toBe(id)
  })

  it('carries no mark while nothing is unwritten', async () => {
    const { decks, tab } = await openDeck()

    expect(decks.kind.getMark?.(tab)).toBeUndefined()
  })
})

describe('a card written in a deck', () => {
  it('remains in the deck the tab draws', async () => {
    const { tab } = await openDeck()

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)

    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca', 'Vicuña'])
  })

  it('is placed under where the vault files the card model it was cut by', async () => {
    const { tab } = await openDeck()

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.deck.value.cards.at(-1)?.cardModelPath).toBe('Animal.md')
  })

  it('leaves the tab unsaved, and marks it', async () => {
    const { decks, tab } = await openDeck()

    tab.actions.addCard('Animal', [], null)

    expect(tab.data.note.value.state).toBe('unsaved')
    expect(decks.kind.getMark?.(tab)).toBe('unsaved')
  })

  it('reaches the vault as the cards of that file, with the file it was read from', async () => {
    const { decks, tab, written: savedFiles, observed: observedRanks } = await openDeck()

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flush()

    expect(savedFiles).toStrictEqual(['Animals.md Llama, Alpaca, Vicuña'])
    expect(observedRanks).toStrictEqual(['read 1'])
  })

  it('reaches the vault carrying the card id and the heading the file gave it', async () => {
    const { decks, tab, wrote } = await openDeck()

    tab.actions.writeCardField('k7m2xq9fzp', 'Height', 1, 'about 46"')
    await decks.store.flush()

    expect(wrote()[0]?.cards[0]?.cardId).toBe('k7m2xq9fzp')
    expect(wrote()[0]?.cards[0]?.heading).toBe('Llama')
  })

  it('writes nothing where nothing was touched', async () => {
    const { decks, written: savedFiles } = await openDeck()

    await decks.store.flush()

    expect(savedFiles).toStrictEqual([])
  })
})

describe('a deck whose file moved past what was read', () => {
  it('is stale once the write arrives back saying the file changed', async () => {
    const { decks, tab } = await openDeck({ isChanged: true })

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
    } = await openDeck({ isChanged: true })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flush()
    tab.file.keepMine()
    await settle()

    expect(savedFiles).toHaveLength(2)
    expect(observedRanks[1]).toBeNull()
  })

  it('reads the file again when the person accepts its contents', async () => {
    const { decks, tab, getReadCount } = await openDeck({ isChanged: true })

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
    const { tab } = await openDeck({ error: 'deckTooLarge', bound: 8388608 })

    expect(tab.data.errorMessage.value).toBe(words.tooLarge(8388608))
    expect(tab.data.deck.value.cards).toStrictEqual([])
  })

  it('says the note is not a deck where that is what it is', async () => {
    const { tab } = await openDeck({ error: 'notADeck' })

    expect(tab.data.errorMessage.value).toBe(words.notADeck)
  })

  it('says nothing where the deck was read', async () => {
    const { tab } = await openDeck()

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
    const { tab } = await openDeck({ problems: [withoutCardModel] })

    const marks = tab.data.marks.value
    const second = tab.data.deck.value.cards[1]?.id ?? ''
    expect(marks.at.get(second)).toStrictEqual(['a card under no card model'])
  })

  it('remains against no other card', async () => {
    const { tab } = await openDeck({ problems: [withoutCardModel] })

    const first = tab.data.deck.value.cards[0]?.id ?? ''
    expect(tab.data.marks.value.at.has(first)).toBe(false)
  })

  it('is nothing at all where the vault reported none', async () => {
    const { tab } = await openDeck()

    expect(tab.data.marks.value.at.size).toBe(0)
    expect(tab.data.marks.value.whole).toStrictEqual([])
  })
})
