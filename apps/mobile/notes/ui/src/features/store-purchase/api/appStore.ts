/**
 * The App Store as the store of the phone: the AppStore plugin of Capacitor, which reads the prices of the subscriptions,
 * opens the sheet of a purchase, lists the subscriptions the Apple Account pays for and opens the sheet where they are
 * managed. A purchase stays unfinished, and is listed as not acknowledged, until `finishPurchase`.
 */
import { registerPlugin, type PluginListenerHandle } from '@capacitor/core'
import type { PlanOffer } from '../lib/offeredPlans'
import { createStop, readAnswer } from './pluginAnswer'
import type { PurchaseResult, StoreApi, StorePurchase } from './store'

/** The native half, AppStorePlugin.swift. */
interface AppStorePlugin {
  /** Leaves out a product the App Store does not return. */
  getOffers(request: { productIds: readonly string[] }): Promise<{ offers: PlanOffer[] }>
  /** Rejects while another purchase runs. */
  purchase(request: { productId: string; purchaserId: string }): Promise<PurchaseResult>
  getPurchases(): Promise<{ purchases: StorePurchase[] }>
  syncPurchases(): Promise<object>
  finishPurchase(request: { purchaseId: string }): Promise<object>
  /** Resolves when the sheet closed. Opens `subscriptionsUrl` where the sheet cannot be shown. */
  openManagement(request: { subscriptionsUrl: string }): Promise<object>
  openPaymentMethod(): Promise<object>
  /** Tells of a purchase that no running `purchase` waits for. */
  addListener(event: 'purchasesChanged', listener: () => void): Promise<PluginListenerHandle>
  /** Tells of a plan chosen on the page of the app in the App Store, also of one chosen before the listener was added. */
  addListener(
    event: 'purchaseIntent',
    listener: (event: { productId: string }) => void,
  ): Promise<PluginListenerHandle>
}

const AppStore = registerPlugin<AppStorePlugin>('AppStore')

/** `subscriptionsUrl` is the page of Apple with all subscriptions of the person. */
export function createAppStoreApi(
  subscriptionsUrl: string,
  plugin: AppStorePlugin = AppStore,
): StoreApi {
  return {
    name: 'appStore',
    getOffers: (productIds) =>
      readAnswer(plugin.getOffers({ productIds }).then(({ offers }) => offers)),
    purchase: ({ productId, purchaserId }) =>
      readAnswer(plugin.purchase({ productId, purchaserId })),
    // The period of a plan is not part of its level in the subscription group.
    getPlanStart: ({ tier }) => (tier === 'higher' ? 'atOnce' : 'atPeriodEnd'),
    getPurchases: () => readAnswer(plugin.getPurchases().then(({ purchases }) => purchases)),
    syncPurchases: () => readAnswer(plugin.syncPurchases().then(() => undefined)),
    async finishPurchase(purchaseId) {
      // The App Store lists a purchase that was not finished again, and its next report finishes it.
      await readAnswer(plugin.finishPurchase({ purchaseId }))
    },
    openManagement: () =>
      readAnswer(plugin.openManagement({ subscriptionsUrl }).then(() => 'returned' as const)),
    openPaymentMethod: () => readAnswer(plugin.openPaymentMethod().then(() => undefined)),
    events: {
      watchPurchases: (listener) => createStop(plugin.addListener('purchasesChanged', listener)),
      watchPlanChoices: (listener) =>
        createStop(plugin.addListener('purchaseIntent', ({ productId }) => listener(productId))),
    },
  }
}
