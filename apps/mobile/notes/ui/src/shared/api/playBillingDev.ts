/** The PlayBilling plugin in a desktop browser under `npm run dev`, which has no Google Play: every call rejects. */
import { WebPlugin } from '@capacitor/core'
import type { PlayBillingFailure, PlayBillingPlugin } from './playBilling'

const FAILED: PlayBillingFailure = 'failed'

const reject = (): Promise<never> =>
  Promise.reject(Object.assign(new Error(FAILED), { code: FAILED }))

export function createDevPlayBilling(): PlayBillingPlugin {
  return Object.assign(new WebPlugin(), {
    getOffers: reject,
    purchase: reject,
    getPurchases: reject,
  } satisfies Omit<PlayBillingPlugin, 'addListener'>)
}
