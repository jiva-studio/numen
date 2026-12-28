/**
 * What a deck tab holds, tested without a screen: what it reads, what it writes
 * back, and its behavior when the file changed after it was read.
 */
import { describe, expect, it } from 'vitest'
import type { DeckTabState } from '../../../lib/tabs'
import type { DeckProblem } from '../../../types'
import { t } from '../../../lib/t'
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

describe('a deck whose file was removed', () => {
  it('keeps the edits in the tab, and creates the file again only when the person asks', async () => {
    const { decks, tab, observed } = await openDeck({ isRemoved: true })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flushPending(tab.id)
    expect(tab.data.note.value.state).toBe('gone')
    expect(tab.data.errorMessage.value).toBe('')

    tab.file.keepMine()
    await settle()

    expect(observed).toStrictEqual(['read 1', null])
    expect(tab.data.note.value.state).toBe('clean')
  })
})

describe('a deck whose file changes at every attempt to write it', () => {
  it('says the file is not saved, and keeps the edits', async () => {
    const { decks, tab } = await openDeck({ isChanging: true })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flushPending(tab.id)

    expect(tab.data.errorMessage.value).toBe(t('file.notSaved'))
    expect(tab.data.deck.value.cards.map(getCardName)).toStrictEqual(['Llama', 'Alpaca', 'Vicuña'])
  })
})

describe('a deck whose write got no answer', () => {
  it('is written over the version that write made, though the vault named the new card', async () => {
    const { core, decks, tab, setCards, observed } = await openDeck()
    const { writeDeck } = core
    core.writeDeck = async (path, deck, presented) => {
      await writeDeck(path, deck, presented)
      setCards(
        deck.cards.map((card) => ({
          ...card,
          cardId: card.cardId || 'w9s5jd2b1k',
          cardModelPath: 'Animal.md',
        })),
      )
      core.writeDeck = writeDeck
      throw new Error('no answer')
    }
    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flushPending(tab.id)

    tab.actions.writeCardField('k7m2xq9fzp', 'Name', 1, 'Guanaco')
    await decks.store.flushPending(tab.id)

    expect(observed).toStrictEqual(['read 1', 'read 2'])
  })
})

describe('a deck the vault rejected', () => {
  it('says which bound it is over, and draws no card', async () => {
    const { tab } = await openDeck({ error: 'deckTooLarge', bound: 8388608 })

    expect(tab.data.errorMessage.value).toBe(t('deck.tooLarge', { bytes: 8388608 }))
    expect(tab.data.deck.value.cards).toStrictEqual([])
  })

  it('says the note is not a deck where that is what it is', async () => {
    const { tab } = await openDeck({ error: 'notADeck' })

    expect(tab.data.errorMessage.value).toBe(t('deck.notADeck'))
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
