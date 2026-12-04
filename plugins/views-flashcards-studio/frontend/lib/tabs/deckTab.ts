/**
 * The state of an open deck tab, which the tab hands the editor it draws.
 */
import type { Recomputed } from './recomputed'
import type { OpenNote } from '../buffer/types'
import type { Marks } from '../marks'
import type { DeckCard, DeckSection, CardModel } from '../cards'
import type { BufferDeck } from './deck'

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
interface DeckDataState {
  readonly note: Recomputed<OpenNote>
  readonly deck: Recomputed<BufferDeck>
  readonly deckCards: Recomputed<readonly DeckCard[]>
  readonly sections: Recomputed<readonly DeckSection[]>
  readonly cardModels: Recomputed<readonly CardModel[]>
  readonly marks: Recomputed<Marks>
  readonly errorMessage: Recomputed<string>
}

interface DeckScheduleState {
  readonly scheduled: Recomputed<DeckPreset>
  readonly choices: Recomputed<readonly Choice[]>
  setSchedule(preset: string): void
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

/** What the tab does with the file it shows. */
interface DeckFileActions {
  keepMine(): void
  takeFile(): void
  close(id: string): void
}

/** The state of a deck tab, in named parts. */
export interface DeckTabState {
  readonly id: string
  readonly data: DeckDataState
  readonly schedule: DeckScheduleState
  readonly actions: DeckActions
  readonly file: DeckFileActions
}
