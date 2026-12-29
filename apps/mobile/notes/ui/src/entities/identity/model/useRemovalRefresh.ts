import { onScopeDispose } from 'vue'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'

const REFRESH_INTERVAL_MS = 2000

/**
 * Returns the function that a read of the devices calls once it ended: while a removal waits it calls `load` again
 * two seconds later. Stops with the scope that called it.
 */
export function useRemovalRefresh(
  isRemovalWaiting: () => boolean,
  load: () => Promise<void>,
  timer: Timer = browserTimer,
): () => void {
  let handle: number | undefined
  let isStopped = false

  function stop(): void {
    if (handle !== undefined) timer.stop(handle)
    handle = undefined
  }

  onScopeDispose(() => {
    isStopped = true
    stop()
  }, true)

  return () => {
    stop()
    if (isStopped || !isRemovalWaiting()) return
    handle = timer.start(() => runInBackground(load(), reportFailure), REFRESH_INTERVAL_MS)
  }
}
