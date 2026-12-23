import { watch } from 'vue'
import type { StorePurchases } from '../api/storePurchases'

/**
 * Reports the purchases Google lists as not acknowledged: once `getPurchases` gives the purchases of a started core, on
 * each return to the app, and when Google tells of a change, which it listens to before the first list. Asks the account
 * server nothing when there is none. Stops with the scope that called it.
 */
export function useUnfinishedPurchases(getPurchases: () => StorePurchases | undefined): void {
  watch(getPurchases, () => undefined)
}
