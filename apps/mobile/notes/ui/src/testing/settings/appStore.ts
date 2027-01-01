/**
 * The App Store in memory in place of the native plugin AppStore: the plans it sells in euros, the sheet of a purchase, the
 * subscriptions the Apple Account pays for and the sheet that manages them. A purchase is unfinished until the page
 * finishes it. The tokens and the prices are invented.
 */
import type { createAppStoreApi } from '@/features/store-purchase'
import {
  addListenerTo,
  createGate,
  createMemoryStore,
  createOffer,
  rejectWith,
  type MemoryPurchase,
  type MemoryStoreSetup,
  type PlanChangeEnd,
} from './memoryStore'

type AppStorePlugin = NonNullable<Parameters<typeof createAppStoreApi>[1]>
type AppStoreRequest = Parameters<AppStorePlugin['purchase']>[0]
type PlanOffer = ReturnType<typeof createOffer>

interface PlanChoiceEvent {
  readonly productId: string
}

/** Every plan of `PLANS` at the prices of `PLAY_OFFERS`. */
const APP_OFFERS: readonly PlanOffer[] = [
  createOffer('numen_ultra_yearly', '', 504),
  createOffer('numen_ultra_monthly', '', 60),
  createOffer('numen_max_yearly', '', 252),
  createOffer('numen_max_monthly', '', 30),
  createOffer('numen_plus_yearly', '', 117.6),
  createOffer('numen_plus_monthly', '', 14),
  createOffer('numen_light_yearly', '', 54),
  createOffer('numen_light_monthly', '', 6),
]

/** The levels of the subscription group, the highest first. */
const LEVELS = ['ultra', 'max', 'plus', 'light']

const getLevel = (productId: string): number =>
  LEVELS.findIndex((level) => productId.startsWith(`numen_${level}_`))

/**
 * The Apple Account has one subscription of the group, whose purchase stays the same: a higher level replaces its product
 * at once, and any other one is what it renews as, which answers with the transaction that runs.
 */
function changeProduct(
  { productId }: AppStoreRequest,
  purchases: readonly MemoryPurchase[],
): PlanChangeEnd | undefined {
  const [running, ...others] = purchases
  if (!running) return undefined
  const { purchaseToken, purchasedAt } = running
  const changed =
    getLevel(productId) < getLevel(running.productId)
      ? { productId, purchaseToken, purchasedAt, isAcknowledged: false }
      : { ...running, nextProductId: productId }
  return { purchases: [changed, ...others], purchaseToken }
}

export const getPurchaseId = (purchaseToken: string): string => `id-of-${purchaseToken}`

/** `openLink` opens an address outside the app. */
export function createAppStore(
  setup: MemoryStoreSetup = {},
  openLink: (url: string) => void = () => undefined,
) {
  const { answers, settle, ...memory } = createMemoryStore<AppStoreRequest>(
    APP_OFFERS,
    setup,
    changeProduct,
  )
  const { state, calls } = memory
  const choiceListeners = new Set<(event: PlanChoiceEvent) => void>()
  /** The purchases a sync adds to the listed ones. */
  const unsynced: MemoryPurchase[] = []
  const finished: string[] = []
  let keptChoice: PlanChoiceEvent | undefined
  let openSheet: Promise<undefined> | undefined

  const createReference = (purchaseToken: string) => ({
    purchaseId: getPurchaseId(purchaseToken),
    purchaseToken,
    purchaserId: 'invented-purchaser',
  })

  const plugin: AppStorePlugin = {
    getOffers: async ({ productIds }) => ({ offers: await answers.getOffers(productIds) }),
    purchase: async (request) => {
      const end = await answers.purchase(request)
      if (end.result !== 'purchased') return end
      return { result: end.result, purchase: createReference(end.purchaseToken) }
    },
    getPurchases: async () => {
      const purchases = await answers.getPurchases()
      return { purchases: purchases.map((one) => ({ ...one, ...createReference(one.purchaseToken) })) }
    },
    syncPurchases: async () => {
      calls.push('syncPurchases')
      if (state.failure) return rejectWith(state.failure)
      state.purchases.push(...unsynced.splice(0))
      return {}
    },
    finishPurchase: ({ purchaseId }) => {
      calls.push('finishPurchase')
      finished.push(purchaseId)
      const paid = state.purchases.find((one) => getPurchaseId(one.purchaseToken) === purchaseId)
      if (paid) settle(paid.purchaseToken)
      return Promise.resolve({})
    },
    openManagement: async ({ subscriptionsUrl }) => {
      calls.push('openManagement')
      openLink(subscriptionsUrl)
      await openSheet
      return {}
    },
    openPaymentMethod: () => {
      calls.push('openPaymentMethod')
      return Promise.resolve({})
    },
    addListener: (
      event: 'purchasesChanged' | 'purchaseIntent',
      listener: (event: PlanChoiceEvent) => void,
    ) => {
      if (event === 'purchasesChanged') {
        return answers.watchPurchases(() => listener({ productId: '' }))
      }
      const adding = addListenerTo(choiceListeners, listener)
      if (keptChoice) listener(keptChoice)
      keptChoice = undefined
      return adding
    },
  }

  return {
    ...memory,
    plugin,
    unsynced,
    /** The ids of the finished purchases, in their order. */
    finished,
    /** The account server cannot acknowledge a purchase of the App Store. */
    acknowledge: (_purchaseToken: string): void => undefined,
    /** Chooses a plan on the page of the app in the App Store; the choice waits for a page that listens. */
    choosePlan: (productId: string): void => {
      if (choiceListeners.size === 0) keptChoice = { productId }
      for (const listener of choiceListeners) listener({ productId })
    },
    /** Keeps the sheet of the subscriptions open until the returned call closes it. */
    holdSheet: (): (() => void) => {
      const gate = createGate()
      openSheet = gate.promise
      return gate.release
    },
  }
}
