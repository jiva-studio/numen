/** The PlayBilling plugin in a desktop browser under `npm run dev`, which has no Google Play: every call
 * rejects as on a phone without it. */
import { WebPlugin } from '@capacitor/core'
import type { PlayBillingPlugin } from './playBilling'
import type { StoreFailureReason } from './store'

const FAILURE: StoreFailureReason = 'billingUnavailable'

const reject = (): Promise<never> =>
  Promise.reject(Object.assign(new Error(FAILURE), { code: FAILURE }))

export function createDevPlayBilling(): PlayBillingPlugin {
  return Object.assign(new WebPlugin(), {
    getOffers: reject,
    purchase: reject,
    getPurchases: reject,
  } satisfies Omit<PlayBillingPlugin, 'addListener'>)
}
