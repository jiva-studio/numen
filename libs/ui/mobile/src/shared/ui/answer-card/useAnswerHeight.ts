import { browserClock, measureRect, usePressDrag } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'

const DISMISS_DISTANCE = 48

/** Keeps the chosen height of the open answer and follows the handle during a drag. */
export function useAnswerHeight(sheet: Readonly<Ref<HTMLElement | null>>, dismiss: () => void) {
  const chosen = ref<number>()
  let minimum = 0
  let startY = 0
  const { at, dragging, startPress, abort } = usePressDrag<number, number>({
    getThreshold: () => 4,
    getClock: () => browserClock,
    getDropTargetAt: (_height, point) => point.y - startY,
    move(height, point) {
      if (height - (point.y - startY) > minimum - DISMISS_DISTANCE) return
      chosen.value = minimum - DISMISS_DISTANCE / 2
      abort()
      dismiss()
    },
    commit(height, distance) {
      if (distance === null) return
      const next = height - distance
      if (next <= minimum - DISMISS_DISTANCE) {
        chosen.value = minimum - DISMISS_DISTANCE / 2
        dismiss()
        return
      }
      chosen.value = next > minimum ? next : undefined
    },
  })
  const limit = computed(() => {
    if (!dragging.value || at.value === null) {
      return chosen.value === undefined ? undefined : `${chosen.value}px`
    }
    const height = dragging.value.item - at.value
    const resisted = height < minimum ? minimum - (minimum - height) / 2 : height
    return `${resisted}px`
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

  return { limit, isMoving, onPointerDown }
}
