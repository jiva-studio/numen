import { computed, ref } from 'vue'
import { getDragAxis, isToastSwipe, type DragAxis } from '@/shared/lib/gesture'

/**
 * The drag of a toast by a finger. The toast follows the finger up or sideways. `isAway` is set when the finger lifts
 * far enough from its start; otherwise the toast returns to its place. `style` holds the offset of the toast and
 * `--toast-away`, the offset at which it is off the screen.
 */
export function useToastDrag() {
  const isDragged = ref(false)
  const isAway = ref(false)
  const distance = ref(0)
  const axis = ref<DragAxis>()
  let start: { readonly x: number; readonly y: number } | null = null

  const style = computed(() =>
    axis.value === 'across'
      ? {
          translate: `${distance.value}px 0`,
          '--toast-away': distance.value < 0 ? '-110% 0' : '110% 0',
        }
      : { translate: `0 ${distance.value}px`, '--toast-away': '0 -250%' },
  )

  function reset(): void {
    start = null
    isDragged.value = false
    distance.value = 0
    axis.value = undefined
  }

  function onDown(event: PointerEvent): void {
    reset()
    start = { x: event.clientX, y: event.clientY }
  }

  function onMove(event: PointerEvent): void {
    if (!start) return
    const dx = event.clientX - start.x
    const dy = event.clientY - start.y
    axis.value ??= getDragAxis(dx, dy)
    if (!axis.value) return
    isDragged.value = true
    distance.value = axis.value === 'across' ? dx : Math.min(dy, 0)
  }

  function onUp(event: PointerEvent): void {
    onMove(event)
    start = null
    isDragged.value = false
    isAway.value = axis.value !== undefined && isToastSwipe(axis.value, distance.value)
    if (!isAway.value) distance.value = 0
  }

  return { isDragged, isAway, style, on: { onDown, onMove, onUp, onCancel: reset } }
}
