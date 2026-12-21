import { onBeforeUnmount, onMounted, ref } from 'vue'
import { win } from '@/shared/api/dom'
import type { Position } from '@/shared/lib/math/geometry'

/** Where the pointer moves from the time the caller mounts until it calls `stop`. */
export function useTrackedPointer() {
  const pointer = ref<Position | null>(null)

  function onMove(event: PointerEvent): void {
    pointer.value = { x: event.clientX, y: event.clientY }
  }

  function stop(): void {
    win.removeEventListener('pointermove', onMove, true)
  }

  onMounted(() => win.addEventListener('pointermove', onMove, true))
  onBeforeUnmount(stop)

  return { pointer, stop }
}
