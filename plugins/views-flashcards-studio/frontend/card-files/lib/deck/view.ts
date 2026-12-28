/**
 * UI representation mappings and comparisons for decks and card models.
 */
import type { DeckCard, DeckSection, CardModel } from '../../../lib/cards'
import type { BufferCard, BufferDeck } from '../../../lib/tabs'
import {
  serializeBufferCardsToVaultCards,
  serializeBufferSectionsToVaultSections,
} from './serialize'
import type { CardModelSummary, VaultCard } from '../../../types'

export const createDeckSections = (deck: BufferDeck): readonly DeckSection[] =>
  deck.sections.map(({ id, name }) => ({ id, name }))

/**
 * The cards as the grid draws them, each under the card model its wikilink resolves to.
 */
export const createDeckCards = (
  deck: BufferDeck,
  summaries: readonly CardModelSummary[],
): readonly DeckCard[] => {
  const titles = new Map(summaries.map((summary) => [summary.path, summary.title]))
  return deck.cards.map((card) => ({
    id: card.id,
    section: card.section,
    cardModel: (titles.get(card.cardModelPath) ?? card.cardModelLink) || null,
    filled: card.values.map((value) => ({ field: value.field, text: value.text })),
  }))
}

/**
 * The card models a card may be cut by, under the word a card names one by.
 */
export const createCardModelChoices = (
  summaries: readonly CardModelSummary[],
): readonly CardModel[] => {
  const seenTitles = new Set<string>()
  const cardModels: CardModel[] = []
  for (const summary of summaries) {
    if (!summary.title || seenTitles.has(summary.title)) continue
    seenTitles.add(summary.title)
    cardModels.push({ name: summary.title, fields: summary.fields })
  }
  return cardModels
}

const getWrittenCards = (deck: BufferDeck): readonly Omit<VaultCard, 'heading'>[] =>
  serializeBufferCardsToVaultCards(deck).map(({ heading: _heading, ...card }) => card)

const areDecksEqual = (one: BufferDeck, other: BufferDeck): boolean =>
  one.preamble === other.preamble &&
  one.tail === other.tail &&
  JSON.stringify(serializeBufferSectionsToVaultSections(one)) ===
    JSON.stringify(serializeBufferSectionsToVaultSections(other)) &&
  JSON.stringify(getWrittenCards(one)) === JSON.stringify(getWrittenCards(other))

/**
 * Whether the deck read from the file is the deck that was sent to it. The vault gives a card id to
 * a card sent without one, and finds the card model of every card.
 */
export const isDeckWritten = (read: BufferDeck, sent: BufferDeck): boolean =>
  areDecksEqual(read, {
    ...sent,
    cards: sent.cards.map((card, index) => ({
      ...card,
      cardId: card.cardId || (read.cards[index]?.cardId ?? ''),
      cardModelPath: read.cards[index]?.cardModelPath ?? '',
    })),
  })

/** Whether the vault still has to give a card id to a card of the deck. */
export const hasUnnamedCards = (deck: BufferDeck): boolean =>
  deck.cards.some((card) => card.cardId === '')

/** The deck, each card without a card id under the one the same card has in `known`. */
export const fillCardIds = (deck: BufferDeck, known: BufferDeck): BufferDeck => {
  if (!hasUnnamedCards(deck)) return deck
  const cardIds = new Map(known.cards.map((card) => [card.id, card.cardId]))
  return {
    ...deck,
    cards: deck.cards.map((card) =>
      card.cardId === '' ? { ...card, cardId: cardIds.get(card.id) ?? '' } : card,
    ),
  }
}

/**
 * The deck sent, with what the vault added to it in the file: the card ids, the headings and where the
 * card models are filed. A value that has a heading of its own is another card in the file.
 */
export const applyVaultAdditions = (sent: BufferDeck, readItem: BufferDeck): BufferDeck => {
  if (sent.cards.length !== readItem.cards.length) return applyReadDeck(sent, readItem)
  return {
    ...sent,
    cards: sent.cards.map((card, index) => ({
      ...card,
      cardId: card.cardId || (readItem.cards[index]?.cardId ?? ''),
      heading: readItem.cards[index]?.heading ?? '',
      cardModelPath: readItem.cards[index]?.cardModelPath ?? '',
    })),
  }
}

const getScreenIdsByCardId = (screen: BufferDeck): ReadonlyMap<string, string | null> => {
  const ids = new Map<string, string | null>([['', null]])
  for (const { id, cardId } of screen.cards) ids.set(cardId, ids.has(cardId) ? null : id)
  return ids
}

const applyReadHeadings = (screen: BufferDeck, readItem: BufferDeck): BufferDeck => {
  const getHeading = (pos: number): string => readItem.cards[pos]?.heading ?? ''
  if (screen.cards.every((card, index) => card.heading === getHeading(index))) return screen
  return {
    ...screen,
    cards: screen.cards.map((card, index) => ({ ...card, heading: getHeading(index) })),
  }
}

const applyScreenIds = (screen: BufferDeck, readItem: BufferDeck): BufferDeck => {
  // Stryker disable next-line ConditionalExpression: findIndex for null id yields -1 either way.
  const findSeat = (deck: BufferDeck, section: string | null): number =>
    section === null ? -1 : deck.sections.findIndex((each) => each.id === section)

  const sections =
    screen.sections.length === readItem.sections.length
      ? readItem.sections.map((section, index) => {
          const was = screen.sections[index]
          return was && was.name === section.name && was.preamble === section.preamble
            ? { ...section, id: was.id }
            : section
        })
      : readItem.sections

  // Stryker disable next-line ConditionalExpression: index -1 from seat yields null fallback either way.
  const getSectionId = (section: string | null): string | null =>
    section === null ? null : (sections[findSeat(readItem, section)]?.id ?? null)

  const alongside = screen.cards.length === readItem.cards.length

  const screenIds = getScreenIdsByCardId(screen)
  const getDrawnId = ({ id, cardId }: BufferCard): string | null | undefined =>
    id === cardId ? screenIds.get(cardId) : null

  const cards = readItem.cards.map((card, index) => {
    const withSection = { ...card, section: getSectionId(card.section) }
    const drawnId = getDrawnId(card)
    if (drawnId) return { ...withSection, id: drawnId }
    const was = screen.cards[index]
    if (!alongside || !was || was.cardId !== '' || card.cardId === '') return withSection
    const same =
      was.cardModelLink === card.cardModelLink &&
      was.preamble === card.preamble &&
      findSeat(screen, was.section) === findSeat(readItem, card.section) &&
      JSON.stringify(was.values) === JSON.stringify(card.values)
    return same ? { ...withSection, id: was.id } : withSection
  })

  return { ...readItem, sections, cards }
}

/** The deck read, under the identities on screen: the deck on screen itself where both read the same. */
export const applyReadDeck = (screen: BufferDeck, readItem: BufferDeck): BufferDeck =>
  areDecksEqual(screen, readItem)
    ? applyReadHeadings(screen, readItem)
    : applyScreenIds(screen, readItem)

/**
 * Whether two listings name the same card models, in the same order and with the
 * same fields.
 */
export const areCardModelChoicesEqual = (
  one: readonly CardModelSummary[],
  other: readonly CardModelSummary[],
): boolean =>
  one.length === other.length &&
  one.every((summary, index) => {
    const otherVal = other[index]
    return (
      // Stryker disable next-line ConditionalExpression: array lengths are equal so element at index is never undefined.
      otherVal !== undefined &&
      summary.path === otherVal.path &&
      summary.title === otherVal.title &&
      summary.fields.length === otherVal.fields.length &&
      summary.fields.every((field, seat) => field === otherVal.fields[seat])
    )
  })

/** Where the card model of that title is filed, and nowhere where none is. */
export const findCardModelPath = (summaries: readonly CardModelSummary[], name: string): string =>
  summaries.find((summary) => summary.title === name)?.path ?? ''
