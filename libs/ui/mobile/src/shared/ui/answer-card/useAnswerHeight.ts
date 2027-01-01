import { browserClock, usePressDrag, useViewport } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

/** Keeps the chosen height of the open answer and follows the handle during a drag. */
export function useAnswerHeight(sheet: Readonly<Ref<HTMLElement | null>>, dismiss: () => void) {
  const { viewport, measure } = useViewport(sheet)
  const chosen = ref<string>()
  const isExpanded = computed(() => chosen.value !== undefined)
  let startY = 0
  const { dragging, at, startPress } = usePressDrag<number, number>({
    getThreshold: () => 4,
    getClock: () => browserClock,
    getDropTargetAt: (height, point) => height + startY - point.y,
    commit(_height, limit, point) {
      if (point.y < startY && limit !== null) {
        chosen.value = `${limit}px`
      } else if (isDismissSwipe(point.y - startY)) {
        if (isExpanded.value) chosen.value = undefined
        else dismiss()
      }
    },
  })
  const limit = computed(() => {
    if (at.value === null || at.value <= 0) return chosen.value
    return `${at.value}px`
  })

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0 || !event.isPrimary) return
    measure()
    startY = event.clientY
    startPress(viewport.value.height, event)
  }

  function onClick(event: MouseEvent): void {
    if (event.detail && dragging.value?.hasMoved) return
    chosen.value = isExpanded.value ? undefined : '75dvh'
  }

  return { limit, isExpanded, onPointerDown, onClick }
}
