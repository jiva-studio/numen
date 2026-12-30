/**
 * Google Play in memory in place of the native plugin PlayBilling: the plans it sells in euros, the dialog of a purchase
 * and the subscriptions the Google account pays for. The tokens and the prices are invented.
 */
import type { StoreName } from '@/entities/subscription'
import { createPlayBillingApi, createStorePurchases, type StorePurchases } from '@/features/store-purchase'
import { createMemoryStore, createOffer, rejectWith, type MemoryStoreSetup } from './memoryStore'

type PlayPages = Parameters<typeof createPlayBillingApi>[0]
type PlayBillingPlugin = NonNullable<Parameters<typeof createPlayBillingApi>[1]>
type PlayRequest = Parameters<PlayBillingPlugin['purchase']>[0]
type PlanOffer = Awaited<ReturnType<PlayBillingPlugin['getOffers']>>['offers'][number]

/** Every plan of `PLANS` at the prices of Google: a year saves at least 25%, where the prices of the server save 17%. */
export const PLAY_OFFERS: readonly PlanOffer[] = [
  createOffer('ultra', 'yearly', 504),
  createOffer('ultra', 'monthly', 60),
  createOffer('max', 'yearly', 252),
  createOffer('max', 'monthly', 30),
  createOffer('plus', 'yearly', 117.6),
  createOffer('plus', 'monthly', 14),
  createOffer('light', 'yearly', 54),
  createOffer('light', 'monthly', 6),
]

/** The offers with the yearly plans in francs. */
export const MIXED_OFFERS: readonly PlanOffer[] = PLAY_OFFERS.map((one) =>
  one.basePlanId === 'yearly' ? { ...one, price: one.price.replace('€', 'CHF'), currency: 'CHF' } : one,
)

export function createPlayStore(setup: MemoryStoreSetup = {}) {
  const { answers, settle, ...memory } = createMemoryStore<PlayRequest>(PLAY_OFFERS, setup)

  const plugin: PlayBillingPlugin = {
    getOffers: async ({ productIds }) => {
      const offers = await answers.getOffers(productIds)
      // The native plugin asks Google for no empty list.
      return productIds.length === 0 ? rejectWith('failed') : { offers }
    },
    purchase: async (request) => {
      const end = await answers.purchase(request)
      // The native plugin knows no purchase that waits.
      return end.result === 'pending' ? rejectWith('failed') : end
    },
    getPurchases: async () => ({ purchases: await answers.getPurchases() }),
    addListener: (_event, listener) => answers.watchPurchases(listener),
  }

  return {
    ...memory,
    plugin,
    /** What the account server does with Google once it gave the purchase to an identity. */
    acknowledge: settle,
  }
}

export type PlayStore = ReturnType<typeof createPlayStore>

/**
 * The purchases of the phone of a story, over a Google Play of its own. A phone of the App Store answers the same under
 * the name of that store.
 */
export const createStoryPurchases = (
  phone: Pick<Parameters<typeof createStorePurchases>[0], 'plugins' | 'subscription' | 'usage'>,
  { storeName, ...pages }: PlayPages & { readonly storeName: StoreName },
  setup?: MemoryStoreSetup,
): StorePurchases =>
  createStorePurchases({
    ...phone,
    service: 'test.account.service',
    store: { ...createPlayBillingApi(pages, createPlayStore(setup).plugin), name: storeName },
  })
