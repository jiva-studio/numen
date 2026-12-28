/**
 * What tells a deck from a card model for the tab that edits it: how the vault reads and writes the
 * file, and how a version found in the file meets the one on screen.
 */
import type { Result } from '@numen/plugin-sdk'
import type { Marks } from '../../../lib/marks'
import type { CardsFailure, DeckProblem } from '../../../types'

/** Why a file was not read or not written, with the size that stopped it. */
export interface FileFailure {
  readonly code: CardsFailure
  readonly bound: number
}

/** A file as a read found it. */
export interface FoundFile<Content> {
  readonly content: Content
  readonly title: string
  readonly problems: readonly DeckProblem[]
  readonly at: string
}

/** The card ids the vault gives the cards sent to it without one. */
interface CardIds<Content> {
  isMissing(content: Content): boolean
  /** The content with the card ids that the same cards have in `known`. */
  fill(content: Content, known: Content): Content
}

interface CardFileAccess<Content> {
  read(path: string): Promise<Result<FoundFile<Content>, FileFailure>>
  write(
    path: string,
    content: Content,
    baseline: string | null,
  ): Promise<Result<{ readonly at: string }, FileFailure>>
}

export interface CardFileFormat<Content> {
  readonly empty: Content
  parse(text: string): Content
  serialize(content: Content): string
  readonly file: CardFileAccess<Content>
  /** Whether the content found is the content sent, as the vault writes it. */
  isWritten(found: Content, sent: Content): boolean
  /** The content sent, with what the vault added to it in the file. */
  applyAdditions(sent: Content, found: Content): Content
  /** The content found, under the identities the screen draws the same parts by. */
  applyScreenIds(screen: Content, found: Content): Content
  createMarks(content: Content, problems: readonly DeckProblem[]): Marks
  readonly cardIds?: CardIds<Content>
}
