import { browserClock, usePressDrag, useWholeViewport } from '@numen/ui'
import { computed, ref, useTemplateRef } from 'vue'
import { isDismissSwipe } from '@/shared/lib/gesture'

export function useAnswerHeight(dismiss: () => void) {
  const sheet = useTemplateRef<HTMLElement>('sheet')
  const { viewport } = useWholeViewport(sheet)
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
  const limit = computed(() => (at.value === null ? chosen.value : `${at.value}px`))

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0 || !event.isPrimary) return
    startY = event.clientY
    startPress(viewport.value.height, event)
  }

  function onClick(event: MouseEvent): void {
    if (event.detail && dragging.value?.hasMoved) return
    chosen.value = isExpanded.value ? undefined : '75dvh'
  }

  return { sheet, limit, isExpanded, onPointerDown, onClick }
}
