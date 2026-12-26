/** One change as a row of the table: when, which file, what it did and who made it. */
export interface ChangeRow {
  readonly id: number
  readonly timeText: string
  readonly path: string
  readonly pathBefore: string
  readonly actionText: string
  readonly sourceText: string
}

/**
 * What the table shows, newest first: a change on its own, or the changes of one agent run under
 * the run, placed where its newest change is.
 */
export type HistoryItem =
  | { readonly kind: 'change'; readonly key: string; readonly row: ChangeRow }
  | {
      readonly kind: 'run'
      readonly key: string
      readonly run: string
      readonly rows: readonly ChangeRow[]
      readonly isUndone: boolean
    }

/** One choice of a select: a vault by its id, or a source of the filter: `all`, `person`, `agent`,
 * `plugin`, or `plugin:<id>`. */
export interface Choice {
  readonly id: string
  readonly text: string
}
