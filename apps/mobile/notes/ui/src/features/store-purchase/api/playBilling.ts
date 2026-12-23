/**
 * Google Play on the phone: the PlayBilling plugin of Capacitor, which reads the prices of the subscriptions, opens the
 * dialog of Google for a purchase and lists the subscriptions the Google account pays for.
 */
import { registerPlugin, type PluginListenerHandle } from '@capacitor/core'
import { asFailure, asValue, type Result } from '@numen/result'
import type { PlanOffer } from '../lib/offeredPlans'

/** The codes the native plugin rejects with, `FailureReason` of PlayBillingMapping.java. */
const PLAY_BILLING_FAILURES = [
  'noConnection',
  'billingUnavailable',
  'notOffered',
  'failed',
] as const

/**
 * Why Google Play did not answer: it cannot be reached, it refuses billing on this phone or for this account, it does
 * not sell the product here, or a reason that is not known.
 */
export type PlayBillingFailure = (typeof PLAY_BILLING_FAILURES)[number]

/** The base plan to buy, and the id of the account server that Google keeps with the purchase. */
interface PurchaseRequest {
  readonly productId: string
  readonly basePlanId: string
  readonly purchaserId: string
}

type PurchaseResult =
  | { readonly result: 'purchased'; readonly purchaseToken: string }
  | { readonly result: 'cancelled' }

/** A paid subscription of the Google account, one on hold too; `purchasedAt` is in Unix milliseconds. */
export interface StorePurchase {
  readonly purchaseToken: string
  readonly isAcknowledged: boolean
  readonly purchasedAt: number
}

export interface PlayBillingPlugin {
  /** Leaves out a product Google does not return. */
  getOffers(request: { productIds: readonly string[] }): Promise<{ offers: PlanOffer[] }>
  /** Rejects while another purchase runs. */
  purchase(request: PurchaseRequest): Promise<PurchaseResult>
  getPurchases(): Promise<{ purchases: StorePurchase[] }>
  /** Tells of a purchase that no running `purchase` waits for. */
  addListener(event: 'purchasesChanged', listener: () => void): Promise<PluginListenerHandle>
}

export interface PlayBillingApi {
  getOffers(productIds: readonly string[]): Promise<Result<PlanOffer[], PlayBillingFailure>>
  purchase(request: PurchaseRequest): Promise<Result<PurchaseResult, PlayBillingFailure>>
  getPurchases(): Promise<Result<StorePurchase[], PlayBillingFailure>>
  /** Calls `listener` on each purchase no running `purchase` waits for; returns the stop of the watch. */
  watchPurchases(listener: () => void): () => void
}

const PlayBilling = registerPlugin<PlayBillingPlugin>('PlayBilling', {
  web: import.meta.env.DEV
    ? () => import('./playBillingDev').then((dev) => dev.createDevPlayBilling())
    : undefined,
})

function readFailure(rejection: unknown): PlayBillingFailure {
  const code = rejection instanceof Error && 'code' in rejection ? rejection.code : undefined
  return PLAY_BILLING_FAILURES.find((one) => one === code) ?? 'failed'
}

function readAnswer<T>(answer: Promise<T>): Promise<Result<T, PlayBillingFailure>> {
  return answer.then(asValue, (rejection: unknown) => asFailure(readFailure(rejection)))
}

export function createPlayBillingApi(plugin: PlayBillingPlugin = PlayBilling): PlayBillingApi {
  return {
    getOffers: (productIds) =>
      readAnswer(plugin.getOffers({ productIds }).then(({ offers }) => offers)),
    purchase: (request) => readAnswer(plugin.purchase(request)),
    getPurchases: () => readAnswer(plugin.getPurchases().then(({ purchases }) => purchases)),
    watchPurchases(listener) {
      const adding = plugin.addListener('purchasesChanged', listener)
      // getPurchases still returns a purchase whose event was not heard.
      adding.catch(() => undefined)
      return () => {
        adding.then((handle) => handle.remove()).catch(() => undefined)
      }
    },
  }
}
