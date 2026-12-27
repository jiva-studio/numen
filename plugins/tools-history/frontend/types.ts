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
 * What the table shows, newest first: a change on its own, or the changes of one change set, an
 * agent run or an undo, under the set, placed where its newest change is.
 */
export type HistoryItem =
  | { readonly kind: 'change'; readonly key: string; readonly row: ChangeRow }
  | {
      readonly kind: 'changeSet'
      readonly key: string
      readonly changeSet: string
      readonly rows: readonly ChangeRow[]
      readonly isUndo: boolean
      readonly isUndone: boolean
    }

/** One choice of a select: a vault by its id, or a source of the filter: `all`, `person`, `agent`,
 * `plugin`, or `plugin:<id>`. */
export interface Choice {
  readonly id: string
  readonly text: string
}
