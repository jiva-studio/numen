import { onScopeDispose, ref, watch } from 'vue'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { reportFailure, runInBackground } from '@numen/ui'
import { isScreenShown, watchScreenHidden, watchScreenShown } from '@/shared/api/screen'
import type { SubscriptionApi } from '../api/subscription'

const RETRY_MS = 60_000

/** Rechecks a failed payment while its screen is open. Each delay starts after the preceding read finishes. */
export function usePaymentRefresh(
  api: SubscriptionApi,
  isOpen: () => boolean,
  timer: Timer = browserTimer,
): void {
  const isShown = ref(isScreenShown())
  const stopShown = watchScreenShown(() => {
    isShown.value = true
  })
  const stopHidden = watchScreenHidden(() => {
    isShown.value = false
  })
  onScopeDispose(() => {
    stopShown()
    stopHidden()
  })

  watch(
    () => {
      const state = api.current.value?.state
      if (isShown.value && isOpen() && (state === 'paymentFailed' || state === 'onHold')) {
        return api.known.value?.accountFingerprint
      }
      return undefined
    },
    (account, _, onCleanup) => {
      if (account === undefined) return
      let isStopped = false
      let handle: number

      async function refresh(): Promise<void> {
        await api.refresh()
        if (!isStopped) handle = timer.start(onTimer, RETRY_MS)
      }

      function onTimer(): void {
        runInBackground(refresh(), reportFailure)
      }

      handle = timer.start(onTimer, RETRY_MS)
      onCleanup(() => {
        isStopped = true
        timer.stop(handle)
      })
    },
    { immediate: true, flush: 'sync' },
  )
}
