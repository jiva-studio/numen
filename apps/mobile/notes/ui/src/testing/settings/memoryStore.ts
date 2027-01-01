/**
 * What the stand-ins of both stores share: the offers, the sheet of a purchase and the subscriptions the store account
 * pays for, kept in memory. The tokens and the prices are invented.
 */
import type { createPlayBillingApi } from '@/features/store-purchase'

type StoreApi = ReturnType<typeof createPlayBillingApi>
type Answer<Call extends (...args: never[]) => Promise<unknown>> = Awaited<ReturnType<Call>>
type StoreFailureReason = Extract<Answer<StoreApi['getPurchases']>, { ok: false }>['error']['reason']
type PlanOffer = Extract<Answer<StoreApi['getOffers']>, { ok: true }>['value'][number]

/**
 * A subscription the store account pays for; `purchasedAt` is in Unix milliseconds, and `nextProductId` is the product it
 * renews as when that is another one.
 */
export interface MemoryPurchase {
  readonly productId: string
  readonly nextProductId?: string
  readonly purchaseToken: string
  readonly isAcknowledged: boolean
  readonly purchasedAt: number
}

/** What the person does in the sheet of a purchase, or the failure the plugin rejects the purchase with. */
type SheetEnd = 'pays' | 'closes' | 'waits' | StoreFailureReason

type PurchaseEnd =
  | { readonly result: 'purchased'; readonly purchaseToken: string }
  | { readonly result: 'cancelled' }
  | { readonly result: 'pending' }

/** What the store sells and what its account pays for; `failure` rejects every call. */
export interface MemoryStoreSetup {
  readonly offers?: readonly PlanOffer[]
  readonly purchases?: readonly MemoryPurchase[]
  readonly failure?: StoreFailureReason
}

const MICROS = 1_000_000

export const createOffer = (
  productId: string,
  basePlanId: string,
  units: number,
  currency = 'EUR',
): PlanOffer => ({
  productId,
  basePlanId,
  price: `${units.toFixed(2).replace('.', ',')} ${currency === 'EUR' ? '€' : currency}`,
  priceMicros: units * MICROS,
  currency,
})

export const rejectWith = (failure: StoreFailureReason): Promise<never> =>
  Promise.reject(Object.assign(new Error(failure), { code: failure }))

/** Adds the listener as the `addListener` of a native plugin does. */
export function addListenerTo<Listener>(listeners: Set<Listener>, listener: Listener) {
  listeners.add(listener)
  return Promise.resolve({
    remove: () => {
      listeners.delete(listener)
      return Promise.resolve()
    },
  })
}

/** A promise that waits for `release`. */
export function createGate() {
  let release = (): void => undefined
  const promise = new Promise<undefined>((resolve) => {
    release = () => resolve(undefined)
  })
  return { promise, release }
}

/** The purchases of the store account after a change of the plan, and the token the store gives for it. */
export interface PlanChangeEnd {
  readonly purchases: readonly MemoryPurchase[]
  readonly purchaseToken: string
}

/** What the store does with a paid order; undefined for one that replaces no purchase. */
type ChangePlan<Order> = (
  order: Order,
  purchases: readonly MemoryPurchase[],
  newToken: string,
) => PlanChangeEnd | StoreFailureReason | undefined

/** `Order` is what the plugin of the store takes for a purchase. */
export function createMemoryStore<Order extends { readonly productId: string }>(
  sold: readonly PlanOffer[],
  setup: MemoryStoreSetup,
  changePlan: ChangePlan<Order>,
) {
  const state = {
    offers: setup.offers ?? sold,
    purchases: [...(setup.purchases ?? [])],
    failure: setup.failure,
    /** Rejects only the list of the purchases. */
    purchasesFailure: undefined as StoreFailureReason | undefined,
    dialogEnd: 'pays' as SheetEnd,
  }
  const calls: string[] = []
  const requests: Order[] = []
  const listeners = new Set<() => void>()
  let openDialog: Promise<undefined> | undefined
  let heldOffers: Promise<undefined> | undefined
  let heldPurchases: Promise<undefined> | undefined

  const addPurchase = (purchaseToken: string, productId = 'plus'): void => {
    state.purchases.push({ productId, purchaseToken, isAcknowledged: false, purchasedAt: 0 })
  }

  async function finishDialog(request: Order, purchaseToken: string): Promise<PurchaseEnd> {
    await openDialog
    if (state.dialogEnd === 'closes') return { result: 'cancelled' }
    if (state.dialogEnd === 'waits') return { result: 'pending' }
    if (state.dialogEnd !== 'pays') return rejectWith(state.dialogEnd)
    const change = changePlan(request, state.purchases, purchaseToken)
    if (typeof change === 'string') return rejectWith(change)
    if (change) {
      state.purchases = [...change.purchases]
      return { result: 'purchased', purchaseToken: change.purchaseToken }
    }
    addPurchase(purchaseToken, request.productId)
    return { result: 'purchased', purchaseToken }
  }

  return {
    state,
    /** The names of the calls, in their order. */
    calls,
    /** The purchases whose sheet the store opened. */
    requests,
    /** What a plugin answers with. */
    answers: {
      getOffers: async (productIds: readonly string[]): Promise<PlanOffer[]> => {
        calls.push('getOffers')
        await heldOffers
        if (state.failure) return rejectWith(state.failure)
        return state.offers.filter((one) => productIds.includes(one.productId))
      },
      purchase: (request: Order): Promise<PurchaseEnd> => {
        calls.push('purchase')
        if (state.failure) return rejectWith(state.failure)
        requests.push(request)
        return finishDialog(request, `invented-token-${String(requests.length)}`)
      },
      getPurchases: async (): Promise<MemoryPurchase[]> => {
        calls.push('getPurchases')
        await heldPurchases
        const failure = state.failure ?? state.purchasesFailure
        return failure ? rejectWith(failure) : [...state.purchases]
      },
      watchPurchases: (listener: () => void) => {
        calls.push('addListener purchasesChanged')
        return addListenerTo(listeners, listener)
      },
    },
    countCalls: (name: string): number => calls.filter((one) => one === name).length,
    /** Pays for a subscription outside a running purchase. */
    pay: addPurchase,
    tellOfChange: (): void => {
      for (const listener of listeners) listener()
    },
    settle: (purchaseToken: string): void => {
      state.purchases = state.purchases.map((one) =>
        one.purchaseToken === purchaseToken ? { ...one, isAcknowledged: true } : one,
      )
    },
    /** Keeps the sheet of a purchase open until the returned call ends it. */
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
