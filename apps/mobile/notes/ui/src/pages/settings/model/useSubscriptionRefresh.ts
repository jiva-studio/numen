import { onScopeDispose } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { watchScreenShown } from '@/shared/api/screen'

const LATE_CHANGE_MS = 10_000

/**
 * Calls `load` on each return to the app and once more 10 seconds later: a change made in the store may reach the server
 * after the person is back. Returns what does the same for a person back from the store in the app. Stops with the scope
 * that called it.
 */
export function useSubscriptionRefresh(load: () => Promise<void>, timer: Timer): () => void {
  let isStopped = false
  let handle: number | undefined

  function stop(): void {
    if (handle !== undefined) timer.stop(handle)
    handle = undefined
  }

  function refresh(): void {
    if (isStopped) return
    stop()
    runInBackground(load(), reportFailure)
    handle = timer.start(() => runInBackground(load(), reportFailure), LATE_CHANGE_MS)
  }

  const stopWatch = watchScreenShown(refresh)
  onScopeDispose(() => {
    isStopped = true
    stopWatch()
    stop()
  })
  return refresh
}
