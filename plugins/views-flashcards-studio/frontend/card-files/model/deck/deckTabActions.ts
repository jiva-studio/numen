/**
 * Tab-level card and section mutations for flashcard deck tabs.
 */
import {
  addCard,
  addSection,
  dropCard,
  replaceCardValue,
  findCardModelPath,
  removeCard,
  removeSection,
  renameSection,
  type BufferDeck,
} from '../../lib/deck/deck'
import { generateId } from '../../../api/identity'
import type { CardModelSummary, Value } from '../../../types'

export interface DeckTabActionDeps {
  getDeck: () => BufferDeck
  updateDeck: (deck: BufferDeck) => void
  getCardModelChoices: () => readonly CardModelSummary[]
}

export function createDeckTabActions(deps: DeckTabActionDeps) {
  const { getDeck, updateDeck, getCardModelChoices } = deps
  return {
    addCard: (cardModel: string, values: readonly Value[], section: string | null = null) =>
      updateDeck(
        addCard(getDeck(), cardModel, {
          cardModelPath: findCardModelPath(getCardModelChoices(), cardModel),
          values,
          section,
          generateCardId: generateId,
        }),
      ),
    removeCard: (card: string) => updateDeck(removeCard(getDeck(), card)),
    moveCard: (card: string, target: string | null) =>
      updateDeck(dropCard(getDeck(), card, target)),
    writeCardField: (...[card, field, index, text]: [string, string, number, string]) =>
      updateDeck(replaceCardValue(getDeck(), card, { field, index, text })),
    addSection: (name: string) => updateDeck(addSection(getDeck(), name, generateId)),
    renameSection: (section: string, name: string) =>
      updateDeck(renameSection(getDeck(), section, name)),
    removeSection: (section: string) => updateDeck(removeSection(getDeck(), section)),
  }
}
