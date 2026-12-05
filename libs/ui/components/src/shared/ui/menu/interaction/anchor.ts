/**
 * Where a context menu opens: at the pointer when the pointer asked for it, and under the element
 * the event is handled on when the keyboard did, which reports the event at the corner of the
 * screen. Read it while the event is handled, as the element is known only then.
 */
import { ref } from 'vue'
import { measureRect } from '@/shared/api/dom'
import type { Position } from '@/shared/lib/math/geometry'

export function getContextMenuAnchor(event: MouseEvent): Position {
  const element = event.currentTarget instanceof Element ? event.currentTarget : null
  const box = measureRect(element)
  const isFromKeyboard = event.clientX === 0 && event.clientY === 0 && box !== undefined
  return isFromKeyboard ? { x: box.left, y: box.bottom } : { x: event.clientX, y: event.clientY }
}

/** The anchor of a context menu, which is null while no menu is open. */
export function useContextMenu() {
  const anchor = ref<Position | null>(null)

  const open = (event: MouseEvent): void => {
    event.preventDefault()
    anchor.value = getContextMenuAnchor(event)
  }

  const close = (): void => {
    anchor.value = null
  }

  return { anchor, open, close }
}
