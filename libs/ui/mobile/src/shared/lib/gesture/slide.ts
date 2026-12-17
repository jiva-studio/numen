/**
 * Sliding a held finger to the left to cancel the hold, in CSS pixels
 * of the pointer. Only a slide to the left counts; a slide to the right is
 * none.
 */

/** How far the finger slides before the hold is cancelled. */
const CANCEL_DISTANCE = 120

/** How far the finger slides before the way out is marked. */
const CANCEL_WARNING = 90

/** The slide of a finger that went down at `from` and is now at `at`: zero or less. */
export function getSlide(from: number, at: number): number {
  return Math.min(0, at - from)
}

/** Whether a slide has gone far enough to cancel the hold. */
export function isCancelReached(slide: number): boolean {
  return slide < -CANCEL_DISTANCE
}

/** Whether a slide is close enough to the cancel distance that the close button is marked. */
export function isCancelNear(slide: number): boolean {
  return slide < -CANCEL_WARNING
}

/** How far what is held follows the finger: half of the slide. */
export function getSlideShift(slide: number): number {
  return Math.round(slide / 2)
}

/** How much of what is held stays visible during a slide: fading to three tenths. */
export function getSlideOpacity(slide: number): number {
  return Math.max(0.3, 1 + slide / 200)
}
