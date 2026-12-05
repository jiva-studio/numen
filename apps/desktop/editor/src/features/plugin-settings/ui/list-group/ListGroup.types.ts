/** The words a list card draws. */
export interface ListGroupWords {
  readonly listAdd: string
  readonly listNew: string
  readonly listNone: string
  readonly listRemove: (item: string) => string
}

/**
 * What a list card is drawn from: `at` makes its ids, `name` is its title, `detail` the line under the
 * header and `details` the text the info button opens. `focus` is a request to scroll the card into view,
 * a new object each time.
 */
export interface ListGroupProps {
  at: string
  name: string
  detail: string
  details?: string | undefined
  items: readonly string[]
  isMarked?: boolean
  focus?: object | null
  isChanged?: boolean
  words: ListGroupWords
}
