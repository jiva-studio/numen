/**
 * How a screen of a row moves when the row switches from one screen to
 * another. The screen leaving shrinks, both slide, and the screen arriving
 * grows; a screen enters from its side of the row.
 */
export type ScreenMotion =
  'shown' | 'in-left' | 'in-right' | 'out-left' | 'out-right' | 'hidden-left' | 'hidden-right'

/** The state of the row: the current screen, the one before it, and whether the row has moved at all. */
export interface SwitchPosition {
  readonly current: number
  readonly previous: number
  readonly hasMoved: boolean
}

/** How the screen at `index` moves for a position of the row. */
export function getScreenMotion(index: number, position: SwitchPosition): ScreenMotion {
  const { current, previous, hasMoved } = position
  if (index === current) {
    if (!hasMoved) return 'shown'
    return index > previous ? 'in-right' : 'in-left'
  }
  // Stryker disable next-line EqualityOperator: the screen in force has returned above, so index never equals current here
  if (hasMoved && index === previous) return index < current ? 'out-left' : 'out-right'
  // Stryker disable next-line EqualityOperator: the screen in force has returned above, so index never equals current here
  return index < current ? 'hidden-left' : 'hidden-right'
}

/** The screen a swipe of `step` reaches from `current` in a row of `count`, or `current` at an end. */
export function getNeighbour(current: number, step: -1 | 0 | 1, count: number): number {
  const next = current + step
  return next < 0 || next >= count ? current : next
}
