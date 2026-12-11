/**
 * Pointer gestures on a book: a swipe across the reading area turns the page,
 * and so does a press near either edge. A text selection is a reading action,
 * and releasing it turns nothing.
 */
import { win } from '@numen/ui'
import type { ShallowRef } from 'vue'

import type { PageNavigationAction } from '@numen/ui'
import { dragPage } from '../lib/pageStep'

export interface BookPointerOptions {
  readonly area: Readonly<ShallowRef<HTMLElement | null>>
  readonly paper: Readonly<ShallowRef<HTMLElement | null>>
  readonly navigatePage: (way: PageNavigationAction) => void
  readonly getEdge: (of: HTMLElement) => number
}

/**
 * `turn` performs the page turn in the requested direction, and `getEdge`
 * returns the near edge of the reading area, from which a press is measured.
 */
export function bindBookPointer(options: BookPointerOptions) {
  /** The position where the pointer went down, while it is down. */
  let hand: number | undefined

  /** Whether words of the text stand taken up. */
  const isSelecting = (): boolean => {
    const currentSelection = win.getSelection()
    if (
      !currentSelection ||
      currentSelection.isCollapsed ||
      currentSelection.toString().trim() === ''
    )
      return false
    const text = options.paper.value
    return !!text && !!currentSelection.anchorNode && text.contains(currentSelection.anchorNode)
  }

  const handlePointerDown = (event: PointerEvent) => {
    hand = event.button === 0 ? event.clientX : undefined
  }

  /** The pointer is released. A link is followed and turns nothing. */
  const letGo = (event: PointerEvent) => {
    const from = hand
    hand = undefined
    const box = options.area.value
    if (from === undefined || !box) return
    if ((event.target as HTMLElement | null)?.closest?.('a')) return

    const edge = options.getEdge(box)
    const way = dragPage(from - edge, event.clientX - edge, {
      wide: box.clientWidth,
      hasSelection: isSelecting(),
    })
    if (way) options.navigatePage(way)
  }

  return { handlePointerDown, letGo }
}
