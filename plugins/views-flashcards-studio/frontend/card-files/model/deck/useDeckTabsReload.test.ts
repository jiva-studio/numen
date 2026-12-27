import { describe, expect, it, vi } from 'vitest'
import type { DeckTabState } from '../../../lib/tabs'
import type { DeckProblem } from '../../../types'
import { WORDS as words } from '../../../words'
import { CARDS, getCardName, openDeck, settle } from '../../fixtures/deckTab'
import { DECK } from './kind'

describe('a section of a deck the window holds', () => {
  it('is made at the end, and reaches the vault with the deck', async () => {
    const { decks, tab, wrote } = await openDeck()

    tab.actions.addSection('Roots')
    expect(tab.data.sections.value.map((section) => section.name)).toStrictEqual(['Roots'])

    await decks.store.flush()
    expect(wrote()[0]?.sections).toStrictEqual([{ name: 'Roots', preamble: '' }])
  })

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

  it('lists the card models again when the vault changes', async () => {
    const { core, decks } = await openDeck()
    const cardModels = vi.spyOn(core, 'cardModels')

    decks.applyPathChanges(['Notes.md'])
    await settle()

    expect(cardModels).toHaveBeenCalledTimes(1)
  })

  it('leaves what the grid is drawing standing, where the file reads the same', async () => {
    const one = await openDeck({ problems: [withoutCardModel] })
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
    const one = await openDeck({ problems: [withoutCardModel] })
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
    const one = await openDeck()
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
    const one = await openDeck({ sections: [{ name: 'Roots', preamble: '' }] })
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
    const one = await openDeck()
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
    const one = await openDeck({ sections: [{ name: 'Roots', preamble: '' }] })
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
    const one = await openDeck()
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
    const one = await openDeck()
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
  const renameDeck = (one: Awaited<ReturnType<typeof openDeck>>) =>
    one.decks.applyPathChanges(['Beasts.md'], [{ from: 'Animals.md', to: 'Beasts.md' }])

  it('is the tab it has when it is requested for at the name it now carries', async () => {
    const one = await openDeck()

    renameDeck(one)
    await settle()
    await one.windowTabs.openTab(DECK, 'Beasts.md')
    await settle()

    expect(one.decks.store.getOpenIds()).toHaveLength(1)
    expect(one.windowTabs.each(DECK)).toHaveLength(1)
  })

  it('keeps what the vault returned about it, which remains at the name it went to', async () => {
    const one = await openDeck({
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
    const one = await openDeck()

    renameDeck(one)

    expect(one.decks.getTitle('Beasts.md')).toBe('Animals')
  })
})

describe('a deck the vault could not be reached for', () => {
  it('says the vault could not be reached, where the read reached nothing', async () => {
    const { tab } = await openDeck({ isUnreachable: true })

    expect(tab.data.errorMessage.value).toBe(words.unreachable)
  })

  it('says the file could not be written, where that is what failed', async () => {
    const { decks, tab } = await openDeck({ wrote: 'unreadable' })

    tab.actions.addCard('Animal', [{ field: 'Name', text: 'Vicuña' }], null)
    await decks.store.flushPending(decks.store.getOpenIds()[0] ?? '')

    expect(tab.data.errorMessage.value).toBe(words.notSaved)
  })
})
