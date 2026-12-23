/** One note an answer changed: the name shown, and whether it was deleted, so a tap cannot open it. */
export interface ReplyChange {
  readonly id: string
  readonly text: string
  readonly isDeleted: boolean
}

/** The words of the list of changes. */
export interface ReplyChangeWords {
  readonly deleted: string
  readonly getMore: (count: number) => string
}
