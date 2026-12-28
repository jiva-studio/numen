import { onScopeDispose, ref } from 'vue'
import { win } from '@numen/ui'
import { isDismissDrag } from '@/shared/lib/gesture'

/** The time before the release over which the speed of the finger is measured, in milliseconds. */
const SPEED_TIME = 100

/** The least distance from an open field to a closed one, for a field about as low as its button. */
const SHORTEST_TRAVEL = 72

interface DragPoint {
  readonly y: number
  readonly time: number
}

/** The field a drag closes. `getTravel` is how much higher the field is than its button, in pixels. */
interface CloseDragPorts {
  readonly canClose: () => boolean
  readonly getTravel: () => number
  readonly close: () => void
}

/**
 * Follows a finger that drags a field down into its button. `progress` goes from 0, open, to 1, closed, and is null
 * while no finger drags. A release far enough down, or a flick, closes the field; any other end leaves it open.
 */
export function useCloseDrag({ canClose, getTravel, close }: CloseDragPorts) {
  const progress = ref<number | null>(null)
  let pointerId: number | undefined
  let startY = 0
  let travel = SHORTEST_TRAVEL
  let points: readonly DragPoint[] = []

  function end(): void {
    progress.value = null
    points = []
    win.removeEventListener('pointermove', onPointerMove)
    win.removeEventListener('pointerup', onPointerUp)
    win.removeEventListener('pointercancel', onPointerCancel)
  }

  function addPoint({ clientY, timeStamp }: PointerEvent): void {
    points = [
      ...points.filter(({ time }) => timeStamp - time <= SPEED_TIME),
      { y: clientY, time: timeStamp },
    ]
  }

  function getSpeed(): number {
    const [first] = points
    const last = points.at(-1)
    return first && last && last.time > first.time
      ? (last.y - first.y) / (last.time - first.time)
      : 0
  }

  function onPointerMove(event: PointerEvent): void {
    if (event.pointerId !== pointerId) return
    addPoint(event)
    progress.value = Math.min(1, Math.max(0, event.clientY - startY) / travel)
  }

  function onPointerUp(event: PointerEvent): void {
    if (event.pointerId !== pointerId) return
    addPoint(event)
    const isDismissed = isDismissDrag(event.clientY - startY, getSpeed())
    end()
    if (isDismissed && canClose()) close()
  }

  function onPointerCancel(event: PointerEvent): void {
    if (event.pointerId === pointerId) end()
  }

  onScopeDispose(end)

  return {
    progress,
    onPointerDown(event: PointerEvent): void {
      if (points.length > 0 || !canClose()) return
      pointerId = event.pointerId
      startY = event.clientY
      travel = Math.max(SHORTEST_TRAVEL, getTravel())
      addPoint(event)
      win.addEventListener('pointermove', onPointerMove)
      win.addEventListener('pointerup', onPointerUp)
      win.addEventListener('pointercancel', onPointerCancel)
    },
  }
}
