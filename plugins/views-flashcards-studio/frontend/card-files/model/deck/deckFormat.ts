import { asFailure, asValue } from '@numen/plugin-sdk'
import { generateId } from '../../../api/identity'
import { createMarks } from '../../../lib/marks'
import { NO_DECK } from '../../../lib/tabs'
import type { Cards } from '../../../types'
import {
  applyReadDeck,
  applyVaultAdditions,
  deserializeBufferDeckFromString,
  deserializeVaultDeck,
  fillCardIds,
  hasUnnamedCards,
  isDeckWritten,
  serializeBufferCardsToVaultCards,
  serializeBufferDeckToString,
  serializeBufferSectionsToVaultSections,
  type BufferDeck,
} from '../../lib/deck/deck'
import type { CardFileFormat } from '../file/cardFileFormat'

export const createDeckFormat = (
  cards: Pick<Cards, 'readDeck' | 'writeDeck'>,
): CardFileFormat<BufferDeck> => ({
  empty: NO_DECK,
  parse: deserializeBufferDeckFromString,
  serialize: serializeBufferDeckToString,
  file: {
    read: async (path) => {
      const answer = await cards.readDeck(path)
      if (!answer.ok) return asFailure(answer.error)
      const { deck, at } = answer.value
      return asValue({
        content: deserializeVaultDeck(deck, generateId),
        title: deck.title,
        problems: deck.problems,
        at,
      })
    },
    write: (path, deck, baseline) =>
      cards.writeDeck(
        path,
        {
          preamble: deck.preamble,
          cards: serializeBufferCardsToVaultCards(deck),
          sections: serializeBufferSectionsToVaultSections(deck),
          tail: deck.tail,
        },
        baseline,
      ),
  },
  isWritten: isDeckWritten,
  applyAdditions: applyVaultAdditions,
  applyScreenIds: applyReadDeck,
  createMarks: (deck, problems) =>
    createMarks(
      problems,
      deck.cards.map((card) => card.id),
      [],
    ),
  cardIds: { isMissing: hasUnnamedCards, fill: fillCardIds },
})
