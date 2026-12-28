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
  applyReadHeadings,
  applyScreenIds,
  createDeckCards,
  findCardModelPath,
  areDecksEqual,
  isDeckWritten,
  areCardModelChoicesEqual,
  createDeckSections,
  createCardModelChoices,
} from './view'
export { addCard, dropCard, replaceCardValue, removeCard } from './cards'
export { addSection, removeSection, renameSection } from './sections'
