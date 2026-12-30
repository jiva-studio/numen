/**
 * Google Play as the store of the phone: the PlayBilling plugin of Capacitor, which reads the prices of the
 * subscriptions, opens the dialog of Google for a purchase and lists the subscriptions the Google account pays for, and
 * the pages of Google Play where a subscription is managed.
 */
import { registerPlugin, type PluginListenerHandle } from '@capacitor/core'
import { asFailure, asValue, type Result } from '@numen/result'
import type { PlanOffer } from '../lib/offeredPlans'
import type { PurchaseRequest, StoreApi, StoreFailure } from './store'

/** The codes the native plugin rejects with, `FailureReason` of PlayBillingMapping.java. */
const PLAY_BILLING_FAILURES: readonly StoreFailure[] = [
  'noConnection',
  'billingUnavailable',
  'notOffered',
  'failed',
]

type PlayPurchaseResult =
  | { readonly result: 'purchased'; readonly purchaseToken: string }
  | { readonly result: 'cancelled' }

/** A paid subscription of the Google account, one on hold too; `purchasedAt` is in Unix milliseconds. */
interface PlayPurchase {
  readonly purchaseToken: string
  readonly isAcknowledged: boolean
  readonly purchasedAt: number
}

export interface PlayBillingPlugin {
  /** Leaves out a product Google does not return. */
  getOffers(request: { productIds: readonly string[] }): Promise<{ offers: PlanOffer[] }>
  /** Rejects while another purchase runs. */
  purchase(request: PurchaseRequest): Promise<PlayPurchaseResult>
  getPurchases(): Promise<{ purchases: PlayPurchase[] }>
  /** Tells of a purchase that no running `purchase` waits for. */
  addListener(event: 'purchasesChanged', listener: () => void): Promise<PluginListenerHandle>
}

/** The page of Google Play with all subscriptions of the person, and what opens an address outside the app. */
interface PlayPages {
  readonly subscriptionsUrl: string
  readonly openLink: (url: string) => void
}

const PlayBilling = registerPlugin<PlayBillingPlugin>('PlayBilling', {
  web: import.meta.env.DEV
    ? () => import('./playBillingDev').then((dev) => dev.createDevPlayBilling())
    : undefined,
})

function readFailure(rejection: unknown): StoreFailure {
  const code = rejection instanceof Error && 'code' in rejection ? rejection.code : undefined
  return PLAY_BILLING_FAILURES.find((one) => one === code) ?? 'failed'
}

function readAnswer<T>(answer: Promise<T>): Promise<Result<T, StoreFailure>> {
  return answer.then(asValue, (rejection: unknown) => asFailure(readFailure(rejection)))
}

/** Google keeps the token of a purchase for as long as the subscription runs. */
const addPurchaseId = <T extends { readonly purchaseToken: string }>(purchase: T) => ({
  ...purchase,
  purchaseId: purchase.purchaseToken,
})

function getManageAddress(subscriptionsUrl: string, productId: string): string {
  if (productId === '') return subscriptionsUrl
  return `${subscriptionsUrl}?sku=${encodeURIComponent(productId)}&package=md.numen.notes`
}

export function createPlayBillingApi(
  { subscriptionsUrl, openLink }: PlayPages,
  plugin: PlayBillingPlugin = PlayBilling,
): StoreApi {
  function openProductPage(productId: string): Promise<Result<undefined, StoreFailure>> {
    openLink(getManageAddress(subscriptionsUrl, productId))
    return Promise.resolve(asValue(undefined))
  }

  return {
    name: 'googlePlay',
    getOffers: (productIds) =>
      readAnswer(plugin.getOffers({ productIds }).then(({ offers }) => offers)),
    purchase: (request) =>
      readAnswer(
        plugin.purchase(request).then((answer) =>
          answer.result === 'purchased'
            ? {
                result: answer.result,
                purchase: addPurchaseId({ purchaseToken: answer.purchaseToken }),
              }
            : answer,
        ),
      ),
    getPurchases: () =>
      readAnswer(plugin.getPurchases().then(({ purchases }) => purchases.map(addPurchaseId))),
    // getPurchases reads the current purchases of the Google account.
    syncPurchases: () => Promise.resolve(asValue(undefined)),
    // The account server acknowledges the purchase.
    finishPurchase: () => Promise.resolve(),
    openManagement: openProductPage,
    openPaymentMethod: openProductPage,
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
