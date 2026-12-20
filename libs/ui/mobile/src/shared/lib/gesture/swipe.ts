/**
 * What a finger moved across the screen means, in CSS pixels of the pointer.
 * A swipe is read from where the finger went down to where it came up.
 */

/** How far down a finger travels on a card to put the card away. */
const DISMISS_DISTANCE = 24

/** How far sideways a finger travels on a screen to go to the next one. */
const SWIPE_DISTANCE = 70

/** Whether a finger that moved `dy` down put a card away. */
export function isDismissSwipe(dy: number): boolean {
  return dy > DISMISS_DISTANCE
}

/**
 * Which way a swipe of `dx` across and `dy` down goes through a row of
 * screens: 1 to the next, -1 to the one before, 0 for a swipe that is too
 * short or more down than across.
 */
export function getSwipeStep(dx: number, dy: number): -1 | 0 | 1 {
  if (Math.abs(dx) < SWIPE_DISTANCE || Math.abs(dy) > Math.abs(dx)) return 0
  // Stryker disable next-line EqualityOperator: a swipe shorter than the swipe distance has returned above, so dx is never 0 here
  return dx < 0 ? 1 : -1
}
