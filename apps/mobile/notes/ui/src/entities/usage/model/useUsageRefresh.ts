import { onScopeDispose, watch } from 'vue'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { isScreenShown, watchScreenHidden, watchScreenShown } from '@/shared/api/screen'
import type { UsageApi } from '../api/usage'

const REFRESH_INTERVAL_MS = 5 * 60 * 1000

/**
 * Reads the usage of the allowance while the app is on the screen: once `getApi` gives an API, on each return to the
 * app, and five minutes after each read. No timer runs while the app is hidden. Stops with the scope that called it.
 */
export function useUsageRefresh(
  getApi: () => UsageApi | undefined,
  timer: Timer = browserTimer,
): void {
  let handle: number | undefined
  let revision = 0

  function stop(): void {
    revision += 1
    if (handle !== undefined) timer.stop(handle)
    handle = undefined
  }

  async function refresh(): Promise<void> {
    stop()
    const own = revision
    const api = getApi()
    if (api === undefined || !isScreenShown()) return
    await api.refreshUsage()
    if (own === revision) handle = timer.start(onTimer, REFRESH_INTERVAL_MS)
  }

  function onTimer(): void {
    runInBackground(refresh(), reportFailure)
  }

  watch(getApi, () => runInBackground(refresh(), reportFailure), { immediate: true })
  const stopWatches = [
    watchScreenShown(() => runInBackground(refresh(), reportFailure)),
    watchScreenHidden(stop),
  ]
  onScopeDispose(() => {
    for (const stopWatch of stopWatches) stopWatch()
    stop()
  })
}
