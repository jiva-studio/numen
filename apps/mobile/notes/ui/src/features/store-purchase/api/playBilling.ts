/**
 * Google Play as the store of the phone: the PlayBilling plugin of Capacitor, which reads the prices of the
 * subscriptions, opens the dialog of Google for a purchase and lists the subscriptions the Google account pays for, and
 * the pages of Google Play where a subscription is managed.
 */
import { registerPlugin, type PluginListenerHandle } from '@capacitor/core'
import { asValue, type Result } from '@numen/result'
import type { PlanOffer } from '../lib/offeredPlans'
import { createStop, readAnswer } from './pluginAnswer'
import type { PurchaseRequest, StoreApi, StoreFailure } from './store'

type PlayPurchaseResult =
  | { readonly result: 'purchased'; readonly purchaseToken: string }
  | { readonly result: 'cancelled' }

/** How Google replaces a purchase, by the names PlayBillingMapping.java reads. */
type ReplacementMode = 'chargeProratedPrice' | 'withTimeProration' | 'withoutProration'

/** The last three are given together: the purchase Google replaces. */
interface PlayPurchaseRequest extends Omit<PurchaseRequest, 'replaced'> {
  readonly oldPurchaseToken?: string
  readonly oldProductId?: string
  readonly replacementMode?: ReplacementMode
}

/** A paid subscription of the Google account, one on hold too; `purchasedAt` is in Unix milliseconds. */
interface PlayPurchase {
  readonly productId: string
  readonly purchaseToken: string
  readonly isAcknowledged: boolean
  readonly purchasedAt: number
}

export interface PlayBillingPlugin {
  /** Leaves out a product Google does not return. */
  getOffers(request: { productIds: readonly string[] }): Promise<{ offers: PlanOffer[] }>
  /** Rejects while another purchase runs. */
  purchase(request: PlayPurchaseRequest): Promise<PlayPurchaseResult>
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

const addPurchaseId = <T extends { readonly purchaseToken: string }>(purchase: T) => ({
  ...purchase,
  // Google keeps the token of a purchase for as long as the subscription runs.
  purchaseId: purchase.purchaseToken,
})

function createPlayRequest({
  productId,
  basePlanId,
  purchaserId,
  replaced,
}: PurchaseRequest): PlayPurchaseRequest {
  if (!replaced) return { productId, basePlanId, purchaserId }
  return {
    productId,
    basePlanId,
    purchaserId,
    oldPurchaseToken: replaced.purchaseToken,
    oldProductId: replaced.productId,
    replacementMode: getReplacementMode(productId, replaced),
  }
}

function getReplacementMode(
  productId: string,
  { productId: oldProductId, change }: NonNullable<PurchaseRequest['replaced']>,
): ReplacementMode {
  // Between the base plans of one product Google takes only this mode and the one that charges the full price at once.
  if (productId === oldProductId) return 'withoutProration'
  // Google takes this mode only when the price for the same time goes up.
  return change.tier === 'higher' && change.isSamePeriod ? 'chargeProratedPrice' : 'withTimeProration'
}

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
        plugin.purchase(createPlayRequest(request)).then((answer) =>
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
    events: {
      // getPurchases still returns a purchase whose event was not heard.
      watchPurchases: (listener) => createStop(plugin.addListener('purchasesChanged', listener)),
      // Google Play sells no plan of the app outside it.
      watchPlanChoices: () => () => undefined,
    },
  }
}
