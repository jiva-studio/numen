/**
 * Buying the subscription in the store of the phone in the whole application: the paths from a tap to the page, the same
 * in Google Play and in the App Store. The rules of a purchase are tested in `features/store-purchase`. The native half,
 * the stores (`playStore.ts`, `appStore.ts`), the preferences of the phone and the core behind `fetch` are stood in for; a
 * restart is a new application over the same preferences.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { returnToApp, setVisibility } from '@/shared/testing/screen'
import { openSettings, readPlan, tap, tapTestId } from '@/testing/settings/appScreen'
import { createSubscription } from '@/testing/settings/phone'
import {
  createPhoneCore,
  NO_NETWORK,
  PHONE_IDENTITY,
  STARTED_CORE,
  type PhoneCore,
  type PhoneCoreState,
} from '@/testing/settings/phoneCore'
import { createAppStore, getPurchaseId } from '@/testing/settings/appStore'
import type { MemoryStoreSetup } from '@/testing/settings/memoryStore'
import { createPlayStore } from '@/testing/settings/playStore'
import {
  acceptPurchases,
  answerRestores,
  createReport as createPlayReport,
  failReports,
  failReportsWith,
  listReports,
  listRestores,
  MAX_ON_WEBSITE,
  NO_SUBSCRIPTION,
  PAID,
  PAID_BEFORE,
  PLUS_IN_PLAY,
  PURCHASER,
} from '@/testing/settings/purchasePhone'
import App from './App.vue'

const phone = vi.hoisted(() => ({
  platform: 'android',
  preferences: new Map<string, string>(),
  native: {
    addListener: async () => ({ remove: async () => undefined }),
    setDarkMode: async () => undefined,
    start: async () => ({}),
  },
  stores: { PlayBilling: {}, AppStore: {} },
}))

vi.mock('@capacitor/core', async (importOriginal) => {
  const original = await importOriginal<typeof Capacitor>()
  return {
    ...original,
    Capacitor: {
      ...original.Capacitor,
      isNativePlatform: () => true,
      getPlatform: () => phone.platform,
    },
    registerPlugin: (name: string) =>
      name === 'PlayBilling' || name === 'AppStore' ? phone.stores[name] : phone.native,
  }
})

vi.mock('@capacitor/preferences', () => ({
  Preferences: {
    get: async ({ key }: { key: string }) => ({ value: phone.preferences.get(key) ?? null }),
    set: async ({ key, value }: { key: string; value: string }) => {
      phone.preferences.set(key, value)
    },
  },
}))

const PLUS_ON_HOLD = { ...createSubscription('readOnly'), plan: 'plus-month', role: 'owner', isPaymentFailed: true }
const NOT_CONFIRMED = 'Paid, waiting for confirmation'
const NOT_FOUND = 'No subscription found'

const GOOGLE_PLAY = {
  title: 'Google Play',
  name: 'googlePlay',
  platform: 'android',
  plugin: 'PlayBilling',
  createStore: createPlayStore,
  moveDetail: 'Move the subscription of this Google account to this identity',
  noConnection: "Can't reach Google Play",
  noPlans: 'No plans in Google Play',
  otherAccount: 'If you paid with another Google account, switch to it in the Play Store and try again.',
  otherStore: /Apple|App Store/,
} as const

const APP_STORE = {
  title: 'the App Store',
  name: 'appStore',
  platform: 'ios',
  plugin: 'AppStore',
  createStore: createAppStore,
  moveDetail: 'Move the subscription of this Apple Account to this identity',
  noConnection: "Can't reach the App Store",
  noPlans: 'No plans in the App Store',
  otherAccount: 'If you paid with another Apple Account, sign in to it in the App Store and try again.',
  otherStore: /Google|Play Store/,
} as const

type PhoneStore = typeof GOOGLE_PLAY | typeof APP_STORE

let phoneStore: PhoneStore = GOOGLE_PLAY

function describeInEachStore(name: string, listTests: (store: PhoneStore) => void): void {
  describe.each([GOOGLE_PLAY, APP_STORE])(`${name} in $title`, (store) => {
    beforeEach(() => {
      phoneStore = store
      phone.platform = store.platform
    })
    listTests(store)
  })
}

const createReport = (purchaseToken: string): object => ({
  ...createPlayReport(purchaseToken),
  store: phoneStore.name,
})

const getPlus = () => ({ ...PLUS_IN_PLAY, store: phoneStore.name })

const mounted: VueWrapper[] = []

function closeApps(): void {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
}

async function startApp(
  core: PhoneCore,
  store: { readonly plugin: object },
): Promise<VueWrapper> {
  closeApps()
  vi.stubGlobal('fetch', core.fetch)
  Object.assign(phone.stores[phoneStore.plugin], store.plugin)
  const app = mount(App, { attachTo: document.body })
  mounted.push(app)
  await flushPromises()
  return app
}

async function startPhone(state: Partial<PhoneCoreState> = {}, setup: MemoryStoreSetup = {}) {
  const store = phoneStore.createStore(setup)
  const core = createPhoneCore({ subscription: NO_SUBSCRIPTION, ...state })
  acceptPurchases(core, store, getPlus())
  return { core, store, app: await startApp(core, store) }
}

async function openSubscription(state: Partial<PhoneCoreState> = {}, setup: MemoryStoreSetup = {}) {
  const started = await startPhone(state, setup)
  await openSettings('subscription')
  return started
}

async function startIPhone(
  state: Partial<PhoneCoreState> = {},
  prepareStore: (store: ReturnType<typeof createAppStore>) => void = () => undefined,
) {
  const store = createAppStore()
  const core = createPhoneCore({ subscription: NO_SUBSCRIPTION, ...state })
  acceptPurchases(core, store, getPlus())
  prepareStore(store)
  return { core, store, app: await startApp(core, store) }
}

const findPlans = (app: VueWrapper) => app.findAll('[data-testid="plan"]')

const listPlans = (app: VueWrapper): string[] => findPlans(app).map((row) => row.text())

const has = (app: VueWrapper, testId: string): boolean => app.find(`[data-testid="${testId}"]`).exists()

const readRestoreRow = (app: VueWrapper): string => app.get('[data-testid="restore-purchases"]').text()

const readSheet = (): string => document.querySelector('[role="dialog"]')?.textContent ?? ''

const restorePurchases = (): Promise<void> => tap(/^Restore purchases/)

async function subscribeToPlus(): Promise<void> {
  await tap(/^Plus/)
  await tap('Subscribe')
}

async function showAppAgain(): Promise<void> {
  returnToApp()
  await flushPromises()
}

beforeEach(() => {
  phoneStore = GOOGLE_PLAY
  phone.platform = GOOGLE_PLAY.platform
  phone.native.start = async () => STARTED_CORE
  phone.preferences.clear()
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-23T12:00:00Z') })
})

afterEach(() => {
  closeApps()
  setVisibility('visible')
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describeInEachStore('the plans', ({ noConnection, noPlans, otherStore }) => {
  it('replace their placeholder with the names of the server and the prices of the store, by the month and by the year', async () => {
    const { app, store } = await startPhone()
    const answer = store.holdOffers()
    await openSettings('subscription')
    expect(has(app, 'plans-placeholder')).toBe(true)
    expect(findPlans(app)).toHaveLength(0)

    answer()
    await flushPromises()

    expect(has(app, 'plans-placeholder')).toBe(false)
    expect(listPlans(app)).toEqual([
      expect.stringMatching(/^Light.*6,00 €per month$/),
      expect.stringMatching(/^Plus.*14,00 €per month$/),
      expect.stringMatching(/^Max.*30,00 €per month$/),
      expect.stringMatching(/^Ultra.*60,00 €per month$/),
    ])
    expect(app.text()).toContain('Save 25%')
    expect(app.text()).not.toContain('$')
    expect(readRestoreRow(app)).toBe('Restore purchases')
    await app.get('[role="radio"][value="yearly"]').trigger('click')
    expect(listPlans(app)[0]).toMatch(/^Light.*54,00 €per year$/)
  })

  it('give way to the reason of the store, without the row that restores, until a return to the app loads them', async () => {
    const { app, store } = await openSubscription({}, { failure: 'noConnection' })
    expect(app.text()).toContain(noConnection)
    expect(findPlans(app)).toHaveLength(0)
    expect(has(app, 'restore-purchases')).toBe(false)
    store.state.failure = undefined

    await showAppAgain()

    expect(app.text()).not.toContain(noConnection)
    expect(findPlans(app)).toHaveLength(4)
    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it('leave the row that restores in place when the store sells none of them', async () => {
    const { app } = await openSubscription({}, { offers: [] })

    expect(app.text()).toContain(noPlans)
    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it.each([
    ['bought on the website', MAX_ON_WEBSITE],
    ['of the store on hold', PLUS_ON_HOLD],
  ])('are not shown, nor the row that restores, with a subscription %s', async (_kind, bought) => {
    const subscription = { store: phoneStore.name, ...bought }
    const { app } = await openSubscription({ subscription }, { purchases: [PAID_BEFORE] })

    expect(app.text()).toContain('Current plan')
    expect(findPlans(app)).toHaveLength(0)
    expect(has(app, 'restore-purchases')).toBe(false)
    expect(app.text()).not.toMatch(/website|numen\.md/i)
    expect(app.text()).not.toMatch(otherStore)
  })

  it('shows prices without an identity and creates one only when the person subscribes', async () => {
    const { app, core, store } = await openSubscription({ identity: undefined })
    expect(listPlans(app)).toContainEqual(expect.stringMatching(/^Plus.*14,00 €per month$/))
    expect(core.countCalls('GetSubscription')).toBe(0)
    await tap(/^Plus/)
    expect(core.countCalls('GetOrCreateIdentity')).toBe(0)
    expect(store.requests).toEqual([])
    await tap('Subscribe')
    expect(core.getRequests('GetOrCreateIdentity')).toEqual([{ isReadOnly: false }])
    expect(core.state.identity?.isBackedUp).toBe(false)
    expect(has(app, 'recovery-words')).toBe(false)
    expect(store.requests).toHaveLength(1)
    expect(has(app, 'subscription-thanks')).toBe(true)
  })

  it('keeps the identity after the store closes and uses it on the next attempt', async () => {
    const { core, store } = await openSubscription({ identity: undefined })
    store.state.dialogEnd = 'closes'
    await subscribeToPlus()
    expect(core.state.identity?.isBackedUp).toBe(false)
    expect(listReports(core)).toEqual([])
    store.state.dialogEnd = 'pays'
    await subscribeToPlus()
    expect(core.countCalls('GetOrCreateIdentity')).toBe(1)
    expect(listReports(core)).toHaveLength(1)
  })

  it('shows the reason and leaves the store closed when identity creation fails', async () => {
    const { app, core, store } = await openSubscription({
      identity: undefined,
      identityFailure: NO_NETWORK,
    })
    await subscribeToPlus()
    expect(app.text()).toContain(NO_NETWORK.message)
    expect(core.state.identity).toBeUndefined()
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
  })

  it('does not open the store when the settings close while the identity is being created', async () => {
    const { core, store } = await openSubscription({ identity: undefined })
    const created = core.hold('GetOrCreateIdentity')
    await subscribeToPlus()
    expect(created.countWaiting()).toBe(1)
    await tap('Back')
    await tap('Back')
    await created.answer()
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
  })

  it('are not shown on a phone without an identity, and Restore purchases opens the Account page', async () => {
    const { app, core } = await openSubscription({ identity: undefined }, { purchases: [PAID_BEFORE] })
    expect(findPlans(app)).toHaveLength(0)

    await tap(/^Restore purchases/)

    expect(has(app, 'restore-from-words')).toBe(true)
    expect(listRestores(core)).toEqual([])
    expect(core.countCalls('GetOrCreateIdentity')).toBe(0)
  })
})

describeInEachStore('a purchase', () => {
  it.each([
    ['without a subscription', NO_SUBSCRIPTION, '14,00 € / month'],
    ['with an expired one for a year', createSubscription('readOnly'), '117,60 € / year'],
  ])('goes %s from the tap over the price and the thanks to the shown plan', async (_state, subscription, price) => {
    const identity = { ...PHONE_IDENTITY, isBackedUp: false }
    const { app } = await openSubscription({ identity, subscription })

    await tap(/^Plus/)
    expect(readSheet()).toContain(`${price}, renewed automatically`)
    await tap('Subscribe')

    const thanks = app.get('[data-testid="subscription-thanks"]').text()
    for (const text of ['Thank you', 'You now have the Plus plan', 'All your devices', 'Numen agent', 'Dictation', '20 GB', '5× usage', 'Renews ']) {
      expect(thanks).toContain(text)
    }
    expect(app.find('button[aria-label="Back"]').exists()).toBe(false)
    await tap('Done')
    expect(has(app, 'subscription-thanks')).toBe(false)
    expect(readPlan(app)).toBe('Plus')
    expect(findPlans(app)).toHaveLength(0)
    await tap('Back')
    expect(has(app, 'settings-subscription')).toBe(true)
  })

  it('takes no tap on a plan while it runs', async () => {
    const { app, store } = await openSubscription()
    const endDialog = store.holdDialog()
    await subscribeToPlus()
    expect(store.requests).toHaveLength(1)

    for (const row of findPlans(app)) await row.trigger('click')
    expect(readSheet()).toBe('')

    endDialog()
    await flushPromises()
    expect(store.requests).toHaveLength(1)
  })

  it('is dropped when the settings are closed before the store opens', async () => {
    const { core, store } = await openSubscription()
    const prepare = core.hold('PrepareStorePurchase')
    await subscribeToPlus()
    await tap('Back')
    await tap('Back')
    await prepare.answer()

    expect(core.countCalls('PrepareStorePurchase')).toBe(1)
    expect(store.requests).toEqual([])
  })

  it('without an answer of the server is shown in place of the plans, also after a restart, until it is confirmed', async () => {
    const { core, store } = await openSubscription()
    failReports(core)
    await subscribeToPlus()

    const app = await startApp(core, store)
    await openSettings('subscription')
    expect(app.text()).toContain(NOT_CONFIRMED)
    expect(findPlans(app)).toHaveLength(0)
    acceptPurchases(core, store, getPlus())
    await showAppAgain()

    expect(app.text()).toContain('You now have the Plus plan')
    await tap('Done')
    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).not.toContain(NOT_CONFIRMED)
  })
})

describeInEachStore('a purchase confirmed later', () => {
  it('is reported at the start of the app, and its plan is shown', async () => {
    const { app, core } = await startPhone({}, { purchases: [PAID] })

    expect(listReports(core)).toEqual([createReport('invented-paid')])
    await openSettings('subscription')
    expect(readPlan(app)).toBe('Plus')
  })

  it('opens the thanks from another page of the settings', async () => {
    const { app, store } = await startPhone()
    await openSettings('appearance')
    store.pay('invented-paid')

    await showAppAgain()

    expect(app.text()).toContain('You now have the Plus plan')
    await tap('Done')
    expect(readPlan(app)).toBe('Plus')
  })

  it('opens no thanks outside the settings', async () => {
    const { app, store } = await startPhone()
    store.pay('invented-paid')

    await showAppAgain()

    expect(has(app, 'subscription-thanks')).toBe(false)
  })

  it('opens no thanks while the server still gives no subscription', async () => {
    const { app, core, store } = await openSubscription()
    core.state.storePurchase = {
      ...core.state.storePurchase,
      report: (purchaseToken) => {
        store.acknowledge(purchaseToken)
        return { subscription: getPlus() }
      },
    }

    await subscribeToPlus()

    expect(listReports(core)).toHaveLength(1)
    expect(has(app, 'subscription-thanks')).toBe(false)
  })
})

describeInEachStore('a restore', ({ moveDetail, otherAccount }) => {
  it('moves the subscription of another identity, which is offered in place of the plans', async () => {
    const { app, core } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    answerRestores(core, { 'invented-paid': getPlus() })
    expect(readRestoreRow(app)).toBe(`Restore purchases${moveDetail}`)
    expect(findPlans(app)).toHaveLength(0)
    expect(app.text()).not.toContain('Yearly')
    expect(has(app, 'plans-placeholder')).toBe(false)

    await restorePurchases()

    expect(listRestores(core)).toEqual([createReport('invented-paid')])
    expect(readPlan(app)).toBe('Plus')
    expect(has(app, 'subscription-thanks')).toBe(false)
    expect(has(app, 'restore-purchases')).toBe(false)
  })

  it('that moved nothing says so in a sheet, which leaves the plans', async () => {
    const { app } = await openSubscription()

    await restorePurchases()
    expect(readSheet()).toContain(NOT_FOUND)
    expect(readSheet()).toContain(otherAccount)
    await tap('OK')

    expect(readSheet()).toBe('')
    expect(app.text()).not.toContain(NOT_FOUND)
    expect(findPlans(app)).toHaveLength(4)
  })

  it('is dropped when the identity is deleted', async () => {
    const purchases = [{ ...PAID_BEFORE, purchasedAt: 2 }, { ...PAID_BEFORE, purchaseToken: 'invented-second', purchasedAt: 1 }]
    const { core } = await openSubscription({}, { purchases })
    answerRestores(core, { 'invented-paid': 'ended', 'invented-second': getPlus() })
    const restore = core.hold('RestoreStorePurchase')
    await restorePurchases()

    await tap('Back')
    await tapTestId('settings-account')
    await tap(/^Delete identity/)
    await tap('Delete')
    await restore.answer()

    expect(listRestores(core)).toEqual([createReport('invented-paid')])
  })
})

describe('an iPhone', () => {
  beforeEach(() => {
    phoneStore = APP_STORE
    phone.platform = APP_STORE.platform
  })

  it('orders the product with the id of the account server, and finishes the purchase after its answer', async () => {
    const { core, store } = await startIPhone()
    await openSettings('subscription')
    const report = core.hold('ReportStorePurchase')

    await subscribeToPlus()

    expect(core.getRequests('PrepareStorePurchase')).toEqual([{ plan: 'plus-month', store: 'appStore' }])
    expect(store.requests).toEqual([{ productId: 'numen_plus_monthly', purchaserId: PURCHASER }])
    expect(store.finished).toEqual([])
    await report.answer()
    expect(store.finished).toEqual([getPurchaseId('invented-token-1')])
  })

  it('shows the error of StoreKit when the App Store gives no plans', async () => {
    const { app } = await startIPhone({}, ({ plugin }) => {
      plugin.getOffers = () =>
        Promise.reject(Object.assign(new Error('StoreKitError.unknown'), { code: 'failed' }))
    })

    await openSettings('subscription')

    expect(app.text()).toContain("Purchases aren't available right now")
    expect(app.text()).toContain('StoreKitError.unknown')
    expect(app.text()).not.toContain("The reason isn't known")
  })

  it('shows the reason of the account server when its plans cannot be read', async () => {
    const { app } = await startIPhone({ plans: NO_NETWORK })

    await openSettings('subscription')

    expect(app.text()).toContain("Numen couldn't complete the request")
    expect(app.text()).toContain(NO_NETWORK.message)
    expect(app.text()).not.toContain("Purchases aren't available right now")
  })

  it('shows after 20 seconds which call did not answer, and the plans once it answers', async () => {
    vi.useFakeTimers({
      toFake: ['Date', 'setTimeout', 'clearTimeout'],
      now: new Date('2026-12-23T12:00:00Z'),
    })
    const { app, store } = await startIPhone()
    const answer = store.holdOffers()
    await openSettings('subscription')
    vi.advanceTimersByTime(19_999)
    await flushPromises()
    expect(has(app, 'plans-placeholder')).toBe(true)

    vi.advanceTimersByTime(1)
    await flushPromises()
    expect(has(app, 'plans-placeholder')).toBe(false)
    expect(app.text()).toContain("The App Store isn't answering")
    expect(app.text()).toContain("It didn't send the plans and prices. Try again later.")

    answer()
    await flushPromises()
    expect(findPlans(app)).toHaveLength(4)
  })

  it.each([
    ['alreadySubscribed', 1],
    ['otherIdentity', 1],
    ['ended', 1],
    ['unknownPurchase', 0],
  ])('finishes a purchase answered with %s %i times', async (error, count) => {
    const { core, store } = await startIPhone()
    await openSettings('subscription')
    failReportsWith(core, error)

    await subscribeToPlus()

    expect(listReports(core)).toHaveLength(1)
    expect(store.finished).toHaveLength(count)
  })

  it('leaves a purchase unfinished while the account server does not answer', async () => {
    const { core, store } = await startIPhone()
    await openSettings('subscription')
    failReports(core)

    await subscribeToPlus()

    expect(listReports(core)).toHaveLength(1)
    expect(store.finished).toEqual([])
  })

  it('says that a purchase waits for approval, and takes it once it is approved', async () => {
    const { app, core, store } = await startIPhone()
    await openSettings('subscription')
    store.state.dialogEnd = 'waits'

    await subscribeToPlus()

    expect(app.text()).toContain('Waiting for approval')
    expect(app.text()).toContain('The subscription starts here once the purchase is approved.')
    expect(findPlans(app)).toHaveLength(0)
    expect(listReports(core)).toEqual([])
    store.pay('invented-paid')
    store.tellOfChange()
    await flushPromises()
    expect(app.text()).toContain('You now have the Plus plan')
  })

  it('asks the App Store again for the purchases only on a tap that restores, and once', async () => {
    const { app, core, store } = await startIPhone()
    await openSettings('subscription')
    await showAppAgain()
    expect(store.countCalls('syncPurchases')).toBe(0)
    store.unsynced.push(PAID_BEFORE)
    answerRestores(core, { 'invented-paid': getPlus() })

    await restorePurchases()

    expect(store.countCalls('syncPurchases')).toBe(1)
    expect(readPlan(app)).toBe('Plus')
  })

  it('syncs no purchases when the App Store lists one', async () => {
    const { core, store } = await startIPhone({}, (started) => {
      started.state.purchases = [PAID_BEFORE]
    })
    await openSettings('subscription')
    answerRestores(core, { 'invented-paid': getPlus() })

    await restorePurchases()

    expect(listRestores(core)).toHaveLength(1)
    expect(store.countCalls('syncPurchases')).toBe(0)
  })
})

describe('a plan chosen on the page of the app in the App Store', () => {
  const PLUS_YEARLY = 'numen_plus_yearly'
  const QUESTION = '117,60 € / year, renewed automatically'

  beforeEach(() => {
    phoneStore = APP_STORE
    phone.platform = APP_STORE.platform
  })

  async function choosePlan(store: ReturnType<typeof createAppStore>): Promise<void> {
    store.choosePlan(PLUS_YEARLY)
    await flushPromises()
  }

  it('opens the subscription page and asks about the plan, whose purchase starts with the button', async () => {
    const { app, core, store } = await startIPhone()

    await choosePlan(store)

    expect(has(app, 'restore-purchases')).toBe(true)
    expect(readSheet()).toContain(QUESTION)
    expect(store.requests).toEqual([])
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    await tap('Subscribe')
    expect(core.getRequests('PrepareStorePurchase')).toEqual([{ plan: 'plus-year', store: 'appStore' }])
    expect(store.requests).toEqual([{ productId: PLUS_YEARLY, purchaserId: PURCHASER }])
  })

  it('opens the question when the choice started the app', async () => {
    await startIPhone({}, (store) => store.choosePlan(PLUS_YEARLY))

    expect(readSheet()).toContain(QUESTION)
  })

  it('opens the question over another page of the settings, and only once', async () => {
    const { app, store } = await startIPhone()
    await openSettings('appearance')

    await choosePlan(store)
    expect(readSheet()).toContain(QUESTION)
    await tap('Cancel')
    await showAppAgain()

    expect(readSheet()).toBe('')
    expect(findPlans(app)).toHaveLength(4)
    expect(store.requests).toEqual([])
  })

  it('waits for the App Store to give its price', async () => {
    const { store } = await startIPhone({}, (started) => {
      started.state.failure = 'noConnection'
    })
    await choosePlan(store)
    expect(readSheet()).toBe('')
    store.state.failure = undefined

    await showAppAgain()

    expect(readSheet()).toContain(QUESTION)
  })

  it('is forgotten when the person leaves the page', async () => {
    const { store } = await startIPhone({}, (started) => {
      started.state.failure = 'noConnection'
    })
    await choosePlan(store)
    await tap('Back')
    store.state.failure = undefined

    await openSettings('subscription')

    expect(readSheet()).toBe('')
  })

  it('opens the page of a running subscription and asks nothing', async () => {
    const { app, store } = await startIPhone({ subscription: getPlus() })

    await choosePlan(store)

    expect(readPlan(app)).toBe('Plus')
    expect(readSheet()).toBe('')
  })

  it('asks about a plan from the App Store without creating an identity', async () => {
    const { core, store } = await startIPhone({ identity: undefined })
    await choosePlan(store)
    expect(readSheet()).toContain(QUESTION)
    expect(core.state.identity).toBeUndefined()
    await tap('Cancel')
    expect(core.countCalls('GetOrCreateIdentity')).toBe(0)
    expect(store.requests).toEqual([])
  })
})
