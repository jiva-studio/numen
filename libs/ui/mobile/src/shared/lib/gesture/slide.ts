/**
 * Sliding a held finger to the left to let go of what it holds, in CSS pixels
 * of the pointer. Only a slide to the left counts; a slide to the right is
 * none.
 */

/** How far the finger slides before what it holds is let go. */
export const CANCEL_DISTANCE = 120

/** How far the finger slides before the way out is marked. */
export const CANCEL_WARNING = 90

/** The slide of a finger that went down at `from` and stands at `at`: zero or less. */
export function getSlide(from: number, at: number): number {
  return Math.min(0, at - from)
}

/** Whether a slide has gone far enough to let go. */
export function isCancelReached(slide: number): boolean {
  return slide < -CANCEL_DISTANCE
}

/** Whether a slide is close enough to letting go that the way out is marked. */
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
