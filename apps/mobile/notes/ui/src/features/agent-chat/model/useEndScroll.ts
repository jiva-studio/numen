import { nextTick, watch, type Ref } from 'vue'
import { useWholeViewport } from '@numen/ui'

/** How far in pixels a scroller at its end can be from it, because a scroll offset can be a fraction. */
const TOLERANCE = 2

/**
 * Keeps a scroller that is at its end there when the space under its content changes, and when the scroller gets lower,
 * as it does over the keyboard of a phone that makes the page smaller.
 */
export function useEndScroll(
  scroller: Readonly<Ref<HTMLElement | null>>,
  getSpace: () => number,
): void {
  const { viewport } = useWholeViewport(scroller)

  watch([getSpace, () => viewport.value.height], async ([, height], [, previousHeight]) => {
    const element = scroller.value
    if (!element) return
    const lost = Math.max(0, previousHeight - height)
    const distance = element.scrollHeight - element.scrollTop - element.clientHeight - lost
    if (distance > TOLERANCE) return
    await nextTick()
    element.scrollTop = element.scrollHeight
  })
}
