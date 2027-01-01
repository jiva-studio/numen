import { browserClock, usePressDrag, useViewport } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

/** Keeps the chosen height of the open answer and follows the handle during a drag. */
export function useAnswerHeight(sheet: Readonly<Ref<HTMLElement | null>>, dismiss: () => void) {
  const { viewport, measure } = useViewport(sheet)
  const chosen = ref<number>()
  const closingOffset = ref(0)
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
      const beyond = minimum - next
      if (isDismissSwipe(beyond)) {
        closingOffset.value = beyond
        dismiss()
      }
    },
  })
  const height = computed(() =>
    dragging.value && at.value !== null ? dragging.value.item - at.value : chosen.value,
  )
  const limit = computed(() => (height.value === undefined ? undefined : `${height.value}px`))
  const offset = computed(() => {
    const distance = at.value !== null && height.value !== undefined
      ? Math.max(0, minimum - height.value)
      : closingOffset.value
    return `0 ${distance}px`
  })
  const isMoving = computed(() => at.value !== null)

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0 || !event.isPrimary) return
    measure()
    if (chosen.value === undefined) minimum = viewport.value.height
    startY = event.clientY
    startPress(viewport.value.height, event)
  }

  return { limit, offset, isMoving, onPointerDown }
}
