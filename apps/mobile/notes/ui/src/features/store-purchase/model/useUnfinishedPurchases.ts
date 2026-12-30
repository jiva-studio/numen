import { onScopeDispose, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { watchScreenShown } from '@/shared/api/screen'
import type { StorePurchases } from '../api/storePurchases'

/**
 * Reports the purchases the store lists as not acknowledged: once `getPurchases` gives the purchases of a started core, on
 * each return to the app, and when the store tells of a change, which it listens to before the first list. Asks the account
 * server nothing when there is none. Stops with the scope that called it.
 */
export function useUnfinishedPurchases(getPurchases: () => StorePurchases | undefined): void {
  let stopWatchingStore = (): void => undefined

  function check(): void {
    const purchases = getPurchases()
    if (purchases) runInBackground(purchases.reportUnfinished(), reportFailure)
  }

  watch(
    getPurchases,
    (purchases) => {
      stopWatchingStore()
      // Google Play keeps no event sent while no listener is added.
      stopWatchingStore = purchases?.store.events.watchPurchases(check) ?? (() => undefined)
      check()
    },
    { immediate: true },
  )
  const stopShown = watchScreenShown(check)
  onScopeDispose(() => {
    stopWatchingStore()
    stopShown()
  })
}
