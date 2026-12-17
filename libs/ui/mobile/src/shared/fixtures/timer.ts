/** A timer that runs what waits on it only when a test or a story says so. */
import type { Timer } from '@/shared/api/timer'

export function createManualTimer() {
  const waiting = new Map<number, () => void>()
  let handles = 0
  const timer: Timer = {
    start: (run) => {
      handles += 1
      waiting.set(handles, run)
      return handles
    },
    stop: (handle) => {
      waiting.delete(handle)
    },
  }
  return {
    timer,
    get isWaiting() {
      return waiting.size > 0
    },
    /** Runs everything that is waiting, as if its delay had passed. */
    fire() {
      const due = [...waiting.values()]
      waiting.clear()
      for (const run of due) run()
    },
  }
}
