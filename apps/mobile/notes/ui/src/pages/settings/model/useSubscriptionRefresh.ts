import { onScopeDispose } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { watchScreenShown } from '@/shared/api/screen'

const LATE_CHANGE_MS = 10_000

/**
 * Calls `load` on each return to the app and once more 10 seconds later: a change made in the store may reach the server
 * after the person is back. Stops with the scope that called it.
 */
export function useSubscriptionRefresh(load: () => Promise<void>, timer: Timer): void {
  let handle: number | undefined

  function stop(): void {
    if (handle !== undefined) timer.stop(handle)
    handle = undefined
  }

  function onShown(): void {
    stop()
    runInBackground(load(), reportFailure)
    handle = timer.start(() => runInBackground(load(), reportFailure), LATE_CHANGE_MS)
  }

  const stopWatch = watchScreenShown(onShown)
  onScopeDispose(() => {
    stopWatch()
    stop()
  })
}
