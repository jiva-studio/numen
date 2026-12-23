import { isDismissSwipe } from '@/shared/lib/gesture'

/**
 * The pointer handlers of a box that a swipe down dismisses. A mouse selects the text it is dragged over, so only its
 * drag of the element matched by `gripSelector` counts.
 */
export function createDismissSwipe(gripSelector: string, onDismiss: () => void) {
  let startY: number | null = null

  function onSwipeStart(event: PointerEvent): void {
    const isOnGrip = event.target instanceof Element && event.target.matches(gripSelector)
    startY = event.pointerType === 'mouse' && !isOnGrip ? null : event.clientY
  }

  function onSwipeEnd(event: PointerEvent): void {
    const from = startY
    startY = null
    if (from !== null && isDismissSwipe(event.clientY - from)) onDismiss()
  }

  return { onSwipeStart, onSwipeEnd }
}
