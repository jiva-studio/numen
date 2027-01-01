import { browserClock, measureRect, useFreeSpace, usePressDrag, useWholeViewport } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'

const DISMISS_DISTANCE = 48

/** Keeps the chosen height of the open answer and follows the handle during a drag. */
export function useAnswerHeight(sheet: Readonly<Ref<HTMLElement | null>>, dismiss: () => void) {
  const { viewport } = useWholeViewport(sheet)
  const { room } = useFreeSpace()
  const chosen = ref<number>()
  let minimum = 0
  let startY = 0
  const { at, startPress, abort } = usePressDrag<number, number>({
    getThreshold: () => 4,
    getClock: () => browserClock,
    getDropTargetAt: (height, point) => height - (point.y - startY),
    move() {
      if (at.value !== null && at.value <= minimum - DISMISS_DISTANCE) {
        abort()
        close()
      }
    },
    commit(_height, next) {
      if (next === null) return
      if (next <= minimum - DISMISS_DISTANCE) {
        close()
        return
      }
      chosen.value = next > minimum ? next : undefined
    },
  })
  const limit = computed(() => {
    const height = at.value ?? chosen.value
    if (height === undefined) return undefined
    const resisted = height < minimum ? minimum - (minimum - height) / 2 : height
    return `${resisted}px`
  })
  const isMoving = computed(() => at.value !== null)
  const canResize = computed(() =>
    isMoving.value || chosen.value !== undefined ||
    (room.value.height > 0 && viewport.value.height >= room.value.height / 2 - 1),
  )

  function close(): void {
    chosen.value = minimum - DISMISS_DISTANCE
    dismiss()
  }

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0 || !event.isPrimary) return
    const height = measureRect(sheet.value)?.height
    if (!height) return
    if (chosen.value === undefined) minimum = height
    startY = event.clientY
    startPress(height, event)
  }

  return { limit, isMoving, canResize, onPointerDown }
}
