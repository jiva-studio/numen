import { browserClock, measureRect, usePressDrag } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

/** Keeps the chosen height of the open answer and follows the handle during a drag. */
export function useAnswerHeight(sheet: Readonly<Ref<HTMLElement | null>>, dismiss: () => void) {
  const chosen = ref<number>()
  let minimum = 0
  let startY = 0
  const { at, dragging, startPress } = usePressDrag<number, number>({
    getThreshold: () => 4,
    getClock: () => browserClock,
    getDropTargetAt: (_height, point) => point.y - startY,
    commit(height, distance) {
      if (distance === null) return
      const next = height - distance
      chosen.value = next > minimum ? next : undefined
      if (isDismissSwipe(minimum - next)) dismiss()
    },
  })
  const height = computed(() =>
    dragging.value && at.value !== null ? dragging.value.item - at.value : chosen.value,
  )
  const limit = computed(() =>
    height.value === undefined ? undefined : `${Math.max(0, height.value)}px`,
  )
  const opacity = computed(() => {
    if (height.value === undefined || minimum <= 0) return 1
    return Math.min(1, Math.max(0, height.value / minimum))
  })
  const isMoving = computed(() => at.value !== null)

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0 || !event.isPrimary) return
    const height = measureRect(sheet.value)?.height
    if (!height) return
    if (chosen.value === undefined) minimum = height
    startY = event.clientY
    startPress(height, event)
  }

  return { limit, opacity, isMoving, onPointerDown }
}
