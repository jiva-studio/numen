/**
 * What a navigation row draws. A row with no `category` draws no icon. The accessible name is `label`, or `name` where none is given. A static row (`isStatic`) is no button, opens nothing and has no chevron. The detail ends in an ellipsis, or with `isDetailWrapped` runs on over as many lines as it needs.
 */
export interface NavigationRowProps {
  readonly name: string
  readonly detail: string
  readonly category?: string
  readonly label?: string
  readonly isDimmed?: boolean
  readonly isStatic?: boolean
  readonly isDetailWrapped?: boolean
  readonly marks?: readonly string[]
}
