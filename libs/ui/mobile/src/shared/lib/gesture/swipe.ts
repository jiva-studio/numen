/**
 * What a finger moved across the screen means, in CSS pixels of the pointer.
 * A swipe is read from where the finger went down to where it came up.
 */

/** How far down a finger travels on a card to put the card away. */
const DISMISS_DISTANCE = 24

/** How far a finger moves before the direction of its drag is settled. */
const DRAG_DISTANCE = 6

/** The speed from which a short move is a flick, in pixels a millisecond. */
const FLICK_SPEED = 0.5

/** How far sideways a finger travels on a screen to go to the next one. */
const SWIPE_DISTANCE = 70

/** Whether a finger that moved `dy` down put a card away. */
export function isDismissSwipe(dy: number): boolean {
  return dy > DISMISS_DISTANCE
}

/** Whether a card that followed a finger `dy` down goes away when the finger leaves it at `speed` down. */
export function isDismissDrag(dy: number, speed: number): boolean {
  if (speed > FLICK_SPEED) return dy > DRAG_DISTANCE
  return speed > -FLICK_SPEED && isDismissSwipe(dy)
}

/**
 * Which way a swipe of `dx` across and `dy` down goes through a row of
 * screens: 1 to the next, -1 to the one before, 0 for a swipe that is too
 * short or more down than across.
 */
export function getSwipeStep(dx: number, dy: number): -1 | 0 | 1 {
  if (Math.abs(dx) < SWIPE_DISTANCE || Math.abs(dy) > Math.abs(dx)) return 0
  return dx < 0 ? 1 : -1
}

/** The direction a finger drags a toast in, settled by its first move that is long enough. */
export type DragAxis = 'across' | 'up'

/** The direction of a drag that moved `dx` across and `dy` down so far, undefined while it is too short to tell. */
export function getDragAxis(dx: number, dy: number): DragAxis | undefined {
  if (Math.max(Math.abs(dx), Math.abs(dy)) < DRAG_DISTANCE) return undefined
  return Math.abs(dx) > Math.abs(dy) ? 'across' : 'up'
}

/** Whether a drag of `distance` along `axis` dismisses a toast: sideways in either direction, or up. */
export function isToastSwipe(axis: DragAxis, distance: number): boolean {
  return axis === 'across' ? Math.abs(distance) >= SWIPE_DISTANCE : distance < -DISMISS_DISTANCE
}
