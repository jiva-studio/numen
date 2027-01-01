/**
 * The subscriptions and the answers of the account server for the tests of a purchase, and a phone of the real clients
 * of the subscription, the usage and Google Play over a core and a store in memory. Everything is invented.
 */
import { asValue } from '@numen/result'
import { createSubscriptionApi } from '@/entities/subscription'
import { createUsageApi } from '@/entities/usage'
import { createPlayBillingApi, createStorePurchases } from '@/features/store-purchase'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createSubscription } from './phone'
import {
  createPhoneCore,
  NO_NETWORK,
  STARTED_CORE,
  type PhoneCore,
  type PhoneCoreState,
} from './phoneCore'
import type { MemoryStoreSetup } from './memoryStore'
import { createPlayStore, type PlayStore } from './playStore'

type StoreApi = ReturnType<typeof createPlayBillingApi>

export const PURCHASER = 'invented-purchaser'

export const NO_SUBSCRIPTION = createSubscription('none')
export const PLUS_IN_PLAY = {
  ...createSubscription('active'),
  plan: 'plus-month',
  role: 'owner',
  store: 'googlePlay',
}
export const MAX_ON_WEBSITE = {
  ...createSubscription('active'),
  plan: 'max-month',
  role: 'owner',
  store: 'website',
}

/** A purchase the account server has not confirmed. */
export const PAID = { productId: 'plus', purchaseToken: 'invented-paid', isAcknowledged: false, purchasedAt: 0 }
/** A purchase the account server confirmed, for this identity or for another one. */
export const PAID_BEFORE = { ...PAID, isAcknowledged: true }

const createErrorAnswer = (error: string): object => ({
  subscription: { hasIdentity: false, phase: '' },
  error,
})

/** The names of a purchase of Google Play, whose token is its id. */
export const createReference = (purchaseToken: string) => ({
  purchaseId: purchaseToken,
  purchaseToken,
})

export const createReport = (purchaseToken: string): object => ({
  store: 'googlePlay',
  purchaseToken,
})

export const listReports = (core: PhoneCore): readonly object[] =>
  core.getRequests('ReportStorePurchase')

export const listRestores = (core: PhoneCore): readonly object[] =>
  core.getRequests('RestoreStorePurchase')

/** The account server prepares each purchase, and gives `bought` to the identity for each report. */
export function acceptPurchases(
  core: PhoneCore,
  store: Pick<PlayStore, 'acknowledge'>,
  bought: object = PLUS_IN_PLAY,
): void {
  core.state.storePurchase = {
    prepare: () => ({ purchaserId: PURCHASER }),
    report: (purchaseToken) => {
      store.acknowledge(purchaseToken)
      core.state.subscription = bought
      return { subscription: bought }
    },
  }
}

/** The account server answers each report with the error; the identity has the subscription after it. */
export function failReportsWith(
  core: PhoneCore,
  error: string,
  subscription: object = NO_SUBSCRIPTION,
): void {
  core.state.storePurchase = {
    ...core.state.storePurchase,
    report: () => {
      core.state.subscription = subscription
      return createErrorAnswer(error)
    },
  }
}

export function failReports(core: PhoneCore): void {
  core.state.storePurchase = { ...core.state.storePurchase, report: () => NO_NETWORK }
}

/** Answers a restore by its token: an error, or the subscription it moves. Any other token gets no answer. */
export function answerRestores(
  core: PhoneCore,
  answers: Readonly<Record<string, string | object>>,
): void {
  core.state.restorePurchase = (purchaseToken) => {
    const answer = answers[purchaseToken] ?? NO_NETWORK
    if (typeof answer === 'string') return createErrorAnswer(answer)
    if (answer === NO_NETWORK) return NO_NETWORK
    core.state.subscription = answer
    return { subscription: answer }
  }
}

/** Google Play as the store of the phone, over the stand-in for its plugin. */
export const createPlayApi = ({ plugin }: PlayStore): StoreApi =>
  createPlayBillingApi(
    { subscriptionsUrl: STARTED_CORE.subscriptionsUrl, openLink: () => undefined },
    plugin,
  )

/**
 * The purchases of a phone without a subscription that read its plans, and the core and the Google Play under them.
 * `createApi` replaces the store of the phone.
 */
export async function createPurchasePhone(
  state: Partial<PhoneCoreState> = {},
  play: MemoryStoreSetup = {},
  createApi: (store: PlayStore) => StoreApi = createPlayApi,
) {
  const store = createPlayStore(play)
  const core = createPhoneCore({ subscription: NO_SUBSCRIPTION, ...state })
  acceptPurchases(core, store)
  const api = createApi(store)
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', core.fetch)
  const device = {
    storage: createMemoryStorage(),
    identity: { getIdentity: () => Promise.resolve(asValue(core.state.identity)) },
    getNow: () => Date.parse('2026-12-23T12:00:00Z'),
    storeName: api.name,
  }
  const subscription = createSubscriptionApi(plugins, STARTED_CORE.accountService, device)
  const storePurchases = createStorePurchases({
    plugins,
    service: STARTED_CORE.accountService,
    store: api,
    subscription,
    usage: createUsageApi(plugins, STARTED_CORE.computeService, device),
  })
  await subscription.read()
  return { core, store, subscription, purchases: storePurchases }
}
