import { browserClock, usePressDrag, useViewport } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

/** Keeps the chosen height of the open answer and follows the handle during a drag. */
export function useAnswerHeight(sheet: Readonly<Ref<HTMLElement | null>>, dismiss: () => void) {
  const { viewport, measure } = useViewport(sheet)
  const chosen = ref<string>()
  const closingOffset = ref(0)
  let startY = 0
  const { at, dragging, startPress } = usePressDrag<number, number>({
    getThreshold: () => 4,
    getClock: () => browserClock,
    getDropTargetAt: (_height, point) => point.y - startY,
    commit(height, distance) {
      if (distance === null) return
      if (distance < 0) {
        chosen.value = `${height - distance}px`
      } else if (isDismissSwipe(distance)) {
        closingOffset.value = distance
        dismiss()
      }
    },
  })
  const limit = computed(() =>
    dragging.value && at.value !== null && at.value < 0
      ? `${dragging.value.item - at.value}px`
      : chosen.value,
  )
  const offset = computed(() => `0 ${Math.max(0, at.value ?? closingOffset.value)}px`)
  const isMoving = computed(() => at.value !== null)

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0 || !event.isPrimary) return
    measure()
    startY = event.clientY
    startPress(viewport.value.height, event)
  }

  return { limit, offset, isMoving, onPointerDown }
}
