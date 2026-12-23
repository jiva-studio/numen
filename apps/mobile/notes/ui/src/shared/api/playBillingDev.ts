/** The PlayBilling plugin in a desktop browser under `npm run dev`, which has no Google Play: every call rejects. */
import type { PlayBillingPlugin } from './playBilling'

export function createDevPlayBilling(): PlayBillingPlugin {
  throw new Error('not implemented')
}
