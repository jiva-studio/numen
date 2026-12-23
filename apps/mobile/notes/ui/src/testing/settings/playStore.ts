/**
 * Google Play in memory in place of the native plugin PlayBilling: the plans it sells in euros, the dialog of a purchase
 * and the subscriptions the Google account pays for. The tokens and the prices are invented.
 */
import { createPlayBillingApi, createStorePurchases, type StorePurchases } from '@/features/store-purchase'

type PlayBillingPlugin = NonNullable<Parameters<typeof createPlayBillingApi>[0]>
type PlanOffer = Awaited<ReturnType<PlayBillingPlugin['getOffers']>>['offers'][number]
type StorePurchase = Awaited<ReturnType<PlayBillingPlugin['getPurchases']>>['purchases'][number]

const MICROS = 1_000_000

const createOffer = (productId: string, basePlanId: string, units: number, currency = 'EUR'): PlanOffer => ({
  productId,
  basePlanId,
  price: `${units.toFixed(2).replace('.', ',')} ${currency === 'EUR' ? '€' : currency}`,
  priceMicros: units * MICROS,
  currency,
})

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

/** What the person does in the dialog of Google, or `fails` for a purchase the plugin rejects. */
type DialogEnd = 'pays' | 'closes' | 'fails'

/** What Google Play sells and what its account pays for; `isAway` rejects every call, as a phone without Google Play. */
export interface PlayStoreSetup {
  readonly offers?: readonly PlanOffer[]
  readonly purchases?: readonly StorePurchase[]
  readonly isAway?: boolean
}

function createGate() {
  let release = (): void => undefined
  const promise = new Promise<undefined>((resolve) => {
    release = () => resolve(undefined)
  })
  return { promise, release }
}

export function createPlayStore(setup: PlayStoreSetup = {}) {
  const state = {
    offers: setup.offers ?? PLAY_OFFERS,
    purchases: [...(setup.purchases ?? [])],
    isAway: setup.isAway ?? false,
    dialogEnd: 'pays' as DialogEnd,
  }
  const calls: string[] = []
  const requests: Parameters<PlayBillingPlugin['purchase']>[0][] = []
  const listeners = new Set<() => void>()
  let openDialog: Promise<undefined> | undefined
  let heldOffers: Promise<undefined> | undefined

  const reject = (): Promise<never> => Promise.reject(Object.assign(new Error('failed'), { code: 'failed' }))

  const addPurchase = (purchaseToken: string): void => {
    state.purchases.push({ purchaseToken, isAcknowledged: false, purchasedAt: 0 })
  }

  async function finishDialog(purchaseToken: string): ReturnType<PlayBillingPlugin['purchase']> {
    await openDialog
    if (state.dialogEnd === 'closes') return { result: 'cancelled' }
    if (state.dialogEnd === 'fails') return reject()
    addPurchase(purchaseToken)
    return { result: 'purchased', purchaseToken }
  }

  const plugin: PlayBillingPlugin = {
    getOffers: async ({ productIds }) => {
      calls.push('getOffers')
      await heldOffers
      if (state.isAway) return reject()
      return { offers: state.offers.filter((one) => productIds.includes(one.productId)) }
    },
    purchase: (request) => {
      calls.push('purchase')
      if (state.isAway) return reject()
      requests.push(request)
      return finishDialog(`invented-token-${String(requests.length)}`)
    },
    getPurchases: () => {
      calls.push('getPurchases')
      return state.isAway ? reject() : Promise.resolve({ purchases: [...state.purchases] })
    },
    addListener: (event, listener) => {
      calls.push(`addListener ${event}`)
      listeners.add(listener)
      return Promise.resolve({
        remove: () => {
          listeners.delete(listener)
          return Promise.resolve()
        },
      })
    },
  }

  return {
    plugin,
    state,
    /** The names of the calls, in their order. */
    calls,
    /** The purchases whose dialog Google opened. */
    requests,
    countCalls: (name: string): number => calls.filter((one) => one === name).length,
    /** Pays for a subscription outside a running purchase. */
    pay: addPurchase,
    tellOfChange: (): void => {
      for (const listener of listeners) listener()
    },
    /** What the account server does with Google once it gave the purchase to an identity. */
    acknowledge: (purchaseToken: string): void => {
      state.purchases = state.purchases.map((one) =>
        one.purchaseToken === purchaseToken ? { ...one, isAcknowledged: true } : one,
      )
    },
    /** Keeps the dialog of Google open until the returned call ends it. */
    holdDialog: (): (() => void) => {
      const gate = createGate()
      openDialog = gate.promise
      return gate.release
    },
    /** Holds back the offers until the returned call gives them. */
    holdOffers: (): (() => void) => {
      const gate = createGate()
      heldOffers = gate.promise
      return gate.release
    },
  }
}

export type PlayStore = ReturnType<typeof createPlayStore>

/** The purchases of the phone of a story, over a Google Play of its own. */
export const createStoryPurchases = (
  phone: Pick<Parameters<typeof createStorePurchases>[0], 'plugins' | 'subscription' | 'usage'>,
  setup?: PlayStoreSetup,
): StorePurchases =>
  createStorePurchases({
    ...phone,
    service: 'test.account.service',
    play: createPlayBillingApi(createPlayStore(setup).plugin),
  })
