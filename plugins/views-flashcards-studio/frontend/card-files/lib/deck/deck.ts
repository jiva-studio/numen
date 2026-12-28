/**
 * Flashcard deck domain model, conversions, and operations.
 */
export type { BufferDeck } from '../../../lib/tabs'

export {
  deserializeVaultDeck,
  serializeBufferDeckToString,
  deserializeBufferDeckFromString,
  serializeBufferCardsToVaultCards,
  serializeBufferSectionsToVaultSections,
} from './serialize'
export {
  applyReadDeck,
  applyVaultAdditions,
  fillCardIds,
  hasUnnamedCards,
  createDeckCards,
  findCardModelPath,
  isDeckWritten,
  areCardModelChoicesEqual,
  createDeckSections,
  createCardModelChoices,
} from './view'
export { addCard, dropCard, replaceCardValue, removeCard } from './cards'
export { addSection, removeSection, renameSection } from './sections'
