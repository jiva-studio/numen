/**
 * What a deck tab does to the deck it holds, handed on to be stored.
 */
import { describe, expect, it, vi } from 'vitest'
import { dropCard, type BufferDeck } from '../../lib/deck/deck'
import type { BufferCard } from '../../../lib/tabs'
import { createDeckTabActions } from './deckTabActions'

const card = (id: string): BufferCard => ({
  id,
  cardId: '',
  section: null,
  heading: id,
  cardModelLink: 'Animal',
  cardModelPath: 'Animal.md',
  preamble: '',
  values: [],
})

const DECK: BufferDeck = { preamble: '', cards: [card('a'), card('b')], sections: [], tail: '' }

describe('a card moved', () => {
  it('is stored as the deck with the card moved to where it was dropped', () => {
    const updateDeck = vi.fn<(id: string, deck: BufferDeck) => void>()
    const actions = createDeckTabActions('tab', {
      getDeck: () => DECK,
      updateDeck,
      getCardModelChoices: () => [],
    })

    actions.moveCard('a', null)

    expect(updateDeck).toHaveBeenCalledWith('tab', dropCard(DECK, 'a', null))
    expect(updateDeck.mock.calls[0]?.[1].cards.map((one) => one.id)).toStrictEqual(['b', 'a'])
  })
})

describe('a value written', () => {
  it('is stored in the one the index names, among the values of one field', () => {
    const updateDeck = vi.fn<(id: string, deck: BufferDeck) => void>()
    const values = [
      { field: 'Name', text: 'Llama' },
      { field: 'Name', text: 'Lama glama' },
    ]
    const actions = createDeckTabActions('tab', {
      getDeck: () => ({ ...DECK, cards: [{ ...card('a'), values }] }),
      updateDeck,
      getCardModelChoices: () => [],
    })

    actions.writeCardField('a', 'Name', 2, 'Vicuña')

    expect(updateDeck.mock.calls[0]?.[1].cards[0]?.values.map((one) => one.text)).toStrictEqual([
      'Llama',
      'Vicuña',
    ])
  })
})
