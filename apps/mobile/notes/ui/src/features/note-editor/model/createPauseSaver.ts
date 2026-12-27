import type { Timer } from '@numen/mobile-ui'
import { getMonotonicNow, getWriteDelay } from '@numen/ui'

/**
 * Calls `save` after a pause in the edits given to `schedule`, and at regular times while they go on. `clear` drops the
 * call that waits, and after `stop` nothing is called again.
 */
export function createPauseSaver(timer: Timer, save: () => void) {
  let handle: number | null = null
  let since: number | null = null
  let isStopped = false

  function clear(): void {
    if (handle !== null) timer.stop(handle)
    handle = null
    since = null
  }

  function onPause(): void {
    clear()
    save()
  }

  return {
    schedule: (): void => {
      if (isStopped) return
      const now = getMonotonicNow()
      const firstEditAt = since ?? now
      clear()
      since = firstEditAt
      handle = timer.start(onPause, getWriteDelay(firstEditAt, now))
    },
    isWaiting: (): boolean => handle !== null,
    clear,
    stop: (): void => {
      isStopped = true
      clear()
    },
  }
}
