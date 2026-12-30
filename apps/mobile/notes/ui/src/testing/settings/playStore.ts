/**
 * Google Play in memory in place of the native plugin PlayBilling: the plans it sells in euros, the dialog of a purchase
 * and the subscriptions the Google account pays for. The tokens and the prices are invented.
 */
import type { StoreName } from '@/entities/subscription'
import { createPlayBillingApi, createStorePurchases, type StorePurchases } from '@/features/store-purchase'

type StoreApi = ReturnType<typeof createPlayBillingApi>
type PlayPages = Parameters<typeof createPlayBillingApi>[0]
type PlayBillingPlugin = NonNullable<Parameters<typeof createPlayBillingApi>[1]>
type PlanOffer = Awaited<ReturnType<PlayBillingPlugin['getOffers']>>['offers'][number]
type StoreFailure = Extract<Awaited<ReturnType<StoreApi['getPurchases']>>, { ok: false }>['error']
type PlayPurchase = Awaited<ReturnType<PlayBillingPlugin['getPurchases']>>['purchases'][number]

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

/** What the person does in the dialog of Google, or the failure the plugin rejects the purchase with. */
type DialogEnd = 'pays' | 'closes' | StoreFailure

/** What Google Play sells and what its account pays for; `failure` rejects every call. */
export interface PlayStoreSetup {
  readonly offers?: readonly PlanOffer[]
  readonly purchases?: readonly PlayPurchase[]
  readonly failure?: StoreFailure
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
    failure: setup.failure,
    /** Rejects only the list of the purchases. */
    purchasesFailure: undefined as StoreFailure | undefined,
    dialogEnd: 'pays' as DialogEnd,
  }
  const calls: string[] = []
  const requests: Parameters<PlayBillingPlugin['purchase']>[0][] = []
  const listeners = new Set<() => void>()
  let openDialog: Promise<undefined> | undefined
  let heldOffers: Promise<undefined> | undefined
  let heldPurchases: Promise<undefined> | undefined

  const reject = (failure: StoreFailure): Promise<never> =>
    Promise.reject(Object.assign(new Error(failure), { code: failure }))

  const addPurchase = (purchaseToken: string): void => {
    state.purchases.push({ purchaseToken, isAcknowledged: false, purchasedAt: 0 })
  }

  async function finishDialog(purchaseToken: string): ReturnType<PlayBillingPlugin['purchase']> {
    await openDialog
    if (state.dialogEnd === 'closes') return { result: 'cancelled' }
    if (state.dialogEnd !== 'pays') return reject(state.dialogEnd)
    addPurchase(purchaseToken)
    return { result: 'purchased', purchaseToken }
  }

  const plugin: PlayBillingPlugin = {
    getOffers: async ({ productIds }) => {
      calls.push('getOffers')
      await heldOffers
      if (state.failure) return reject(state.failure)
      // The native plugin asks Google for no empty list.
      if (productIds.length === 0) return reject('failed')
      return { offers: state.offers.filter((one) => productIds.includes(one.productId)) }
    },
    purchase: (request) => {
      calls.push('purchase')
      if (state.failure) return reject(state.failure)
      requests.push(request)
      return finishDialog(`invented-token-${String(requests.length)}`)
    },
    getPurchases: async () => {
      calls.push('getPurchases')
      await heldPurchases
      const failure = state.failure ?? state.purchasesFailure
      return failure ? reject(failure) : { purchases: [...state.purchases] }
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
    /** Holds back the list of the purchases until the returned call gives it. */
    holdPurchases: (): (() => void) => {
      const gate = createGate()
      heldPurchases = gate.promise
      return gate.release
    },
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
  setup?: PlayStoreSetup,
): StorePurchases =>
  createStorePurchases({
    ...phone,
    service: 'test.account.service',
    store: { ...createPlayBillingApi(pages, createPlayStore(setup).plugin), name: storeName },
  })
