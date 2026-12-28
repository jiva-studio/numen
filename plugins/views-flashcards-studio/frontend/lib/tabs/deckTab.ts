/**
 * The state of an open deck tab, which the tab hands the editor it draws.
 */
import type { Recomputed } from './recomputed'
import type { DeckCard, DeckSection, CardModel } from '../cards'
import type { BufferDeck } from './deck'
import type { TabFileActions, TabFileData } from './tabFile'

/** The preset a deck is scheduled by, as the line at the top of it draws it. */
export interface DeckPreset {
  readonly path: string
  readonly name: string
  readonly errorMessage: string
}

/** One preset a deck may be put on, as the line offers it. */
export interface Choice {
  readonly path: string
  readonly name: string
}

/** Reactive data state of an open deck tab. */
interface DeckDataState extends TabFileData {
  readonly deck: Recomputed<BufferDeck>
  readonly deckCards: Recomputed<readonly DeckCard[]>
  readonly sections: Recomputed<readonly DeckSection[]>
  readonly cardModels: Recomputed<readonly CardModel[]>
}

interface DeckScheduleState {
  readonly scheduled: Recomputed<DeckPreset>
  readonly choices: Recomputed<readonly Choice[]>
  setSchedule(preset: string): void
  /** Reads which preset the deck is scheduled by. */
  refresh(): Promise<void>
}

/** Edits to the cards and sections of a deck tab. */
interface DeckActions {
  addCard(
    cardModel: string,
    values: readonly { field: string; text: string }[],
    section: string | null,
  ): void
  removeCard(card: string): void
  moveCard(card: string, target: string | null): void
  writeCardField(card: string, field: string, index: number, text: string): void
  addSection(name: string): void
  renameSection(section: string, name: string): void
  removeSection(section: string): void
}

/** The state of a deck tab, in named parts. */
export interface DeckTabState {
  readonly id: string
  readonly data: DeckDataState
  readonly schedule: DeckScheduleState
  readonly actions: DeckActions
  readonly file: TabFileActions
}
