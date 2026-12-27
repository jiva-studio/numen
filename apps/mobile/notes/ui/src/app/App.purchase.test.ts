/**
 * Buying the subscription in Google Play in the whole application, and the purchases the account server has not heard
 * of. The native half, Google Play (`playStore.ts`), the preferences of the phone and the core behind `fetch` are stood
 * in for; a restart is a new application over the same preferences.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { COMPUTER_WORDS } from '@/shared/testing/identityWire'
import { openSettings, readPlan, tap, tapTestId } from '@/testing/settings/appScreen'
import { createSubscription, PLANS } from '@/testing/settings/phone'
import {
  createPhoneCore,
  NO_NETWORK,
  PHONE_IDENTITY,
  STARTED_CORE,
  type PhoneCore,
  type PhoneCoreState,
} from '@/testing/settings/phoneCore'
import {
  createPlayStore,
  MIXED_OFFERS,
  PLAY_OFFERS,
  type PlayStore,
  type PlayStoreSetup,
} from '@/testing/settings/playStore'
import App from './App.vue'

const phone = vi.hoisted(() => ({
  preferences: new Map<string, string>(),
  native: {
    addListener: async () => ({ remove: async () => undefined }),
    setDarkMode: async () => undefined,
    start: async () => ({}),
  },
  play: {},
}))

vi.mock('@capacitor/core', async (importOriginal) => {
  const original = await importOriginal<typeof Capacitor>()
  return {
    ...original,
    Capacitor: { ...original.Capacitor, isNativePlatform: () => true },
    registerPlugin: (name: string) => (name === 'PlayBilling' ? phone.play : phone.native),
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

interface NoticeWords {
  readonly title: string
  readonly text: string
}

const NO_CONNECTION: NoticeWords = {
  title: "Can't reach Google Play",
  text: 'Check your internet connection and try again.',
}
const BILLING_UNAVAILABLE: NoticeWords = {
  title: "Google Play doesn't allow purchases",
  text: 'Check the Google account, the payment method and updates in the Play Store. Your country or this phone may not allow purchases.',
}
const NOT_OFFERED: NoticeWords = {
  title: "No plans in Google Play",
  text: 'Check the account and country in the Play Store; the subscription may not be sold there.',
}
const UNKNOWN_REASON: NoticeWords = {
  title: "Purchases aren't available right now",
  text: "The reason isn't known. Try again later.",
}
/** The text is that of Numen Account. */
const SERVER_FAILED: NoticeWords = { title: "Numen couldn't complete the request", text: NO_NETWORK.message }
const NOT_CONFIRMED: NoticeWords = {
  title: 'Paid, waiting for confirmation',
  text: "Numen tries again by itself. You don't need to pay again.",
}
const NOT_FOUND: NoticeWords = {
  title: 'No subscription found',
  text: 'If you paid with another Google account, switch to it in the Play Store and try again.',
}
const NOTICES = [
  NO_CONNECTION,
  BILLING_UNAVAILABLE,
  NOT_OFFERED,
  UNKNOWN_REASON,
  SERVER_FAILED,
  NOT_CONFIRMED,
  NOT_FOUND,
]
/** Each failure of Google Play with its notice. */
const PLAY_FAILURES = [
  ['noConnection', NO_CONNECTION],
  ['billingUnavailable', BILLING_UNAVAILABLE],
  ['notOffered', NOT_OFFERED],
  ['failed', UNKNOWN_REASON],
] as const
const RESTORE_DETAIL = 'A subscription bought with this store account'
const MOVE_DETAIL = 'Move the subscription of this Google account to this identity'

const PURCHASER = 'invented-purchaser'
const NO_SUBSCRIPTION = createSubscription('none')
const PLUS_IN_PLAY = { ...createSubscription('active'), plan: 'plus-month', role: 'owner', store: 'googlePlay' }
const MAX_ON_WEBSITE = { ...createSubscription('active'), plan: 'max-month', role: 'owner', store: 'website' }
const PLUS_ON_HOLD = { ...createSubscription('readOnly'), plan: 'plus-month', role: 'owner', store: 'googlePlay', isPaymentFailed: true }
const NOT_BACKED_UP = { ...PHONE_IDENTITY, isBackedUp: false }
const PAID = { purchaseToken: 'invented-paid', isAcknowledged: false, purchasedAt: 0 }
const PAID_BEFORE = { ...PAID, isAcknowledged: true }

const mounted: VueWrapper[] = []

function closeApps(): void {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
}

async function startApp(core: PhoneCore, store: PlayStore): Promise<VueWrapper> {
  closeApps()
  vi.stubGlobal('fetch', core.fetch)
  Object.assign(phone.play, store.plugin)
  const app = mount(App, { attachTo: document.body })
  mounted.push(app)
  await flushPromises()
  return app
}

function createSaleAnswers(core: PhoneCore, store: PlayStore): PhoneCoreState['storePurchase'] {
  return {
    prepare: () => ({ purchaserId: PURCHASER }),
    report: (purchaseToken) => {
      store.acknowledge(purchaseToken)
      core.state.subscription = PLUS_IN_PLAY
      return { subscription: PLUS_IN_PLAY }
    },
  }
}

async function startPhone(state: Partial<PhoneCoreState> = {}, play: PlayStoreSetup = {}) {
  const store = createPlayStore(play)
  const core = createPhoneCore({ subscription: NO_SUBSCRIPTION, ...state })
  if (state.storePurchase === undefined) core.state.storePurchase = createSaleAnswers(core, store)
  return { core, store, app: await startApp(core, store) }
}

async function openSubscription(state: Partial<PhoneCoreState> = {}, play: PlayStoreSetup = {}) {
  const started = await startPhone(state, play)
  await openSettings('subscription')
  return started
}

function refuseReport(core: PhoneCore, error: string, subscription: object = NO_SUBSCRIPTION): void {
  core.state.storePurchase = {
    ...core.state.storePurchase,
    report: () => {
      core.state.subscription = subscription
      return { subscription: { hasIdentity: false, phase: '' }, error }
    },
  }
}

function failReport(core: PhoneCore): void {
  core.state.storePurchase = { ...core.state.storePurchase, report: () => NO_NETWORK }
}

function answerRestore(core: PhoneCore, store: PlayStore, answers: Readonly<Record<string, string | object>>): void {
  core.state.restorePurchase = (purchaseToken) => {
    const answer = answers[purchaseToken] ?? NO_NETWORK
    if (answer === NO_NETWORK) return NO_NETWORK
    if (typeof answer === 'string') return { subscription: { hasIdentity: false, phase: '' }, error: answer }
    store.acknowledge(purchaseToken)
    core.state.subscription = answer
    return { subscription: answer }
  }
}

const getRestoreRequests = (core: PhoneCore): readonly object[] => core.getRequests('RestoreStorePurchase')

const restorePurchases = (): Promise<void> => tap(/^Restore purchases/)

const listNoticeTitles = (page: string): string[] =>
  NOTICES.flatMap(({ title }) => page.split(title).slice(1).map(() => title))

function expectOnlyNotice(app: VueWrapper, { title, text }: NoticeWords): void {
  expect(listNoticeTitles(app.text())).toEqual([title])
  expect(app.text()).toContain(text)
}

function expectInPlaceOfPlans(app: VueWrapper, notice: NoticeWords): void {
  expectOnlyNotice(app, notice)
  expect(findPlans(app)).toHaveLength(0)
  expect(has(app, 'restore-purchases')).toBe(![NO_CONNECTION, BILLING_UNAVAILABLE, UNKNOWN_REASON].includes(notice))
}

const findSheet = (): Element | null => document.querySelector('[role="dialog"]')

function expectRestoreSheet({ title, text }: NoticeWords): void {
  expect(findSheet()?.textContent).toContain(title)
  expect(findSheet()?.textContent).toContain(text)
}

function expectMoveOffered(app: VueWrapper): void {
  expect(app.get('[data-testid="restore-purchases"]').text()).toBe(`Restore purchases${MOVE_DETAIL}`)
  expect(findPlans(app)).toHaveLength(0)
  expect(app.text()).not.toContain('Yearly')
  expect(has(app, 'plans-placeholder')).toBe(false)
  expectNoNotice()
}

function expectPlansOffered(app: VueWrapper): void {
  expect(findPlans(app)).toHaveLength(4)
  expect(app.get('[data-testid="restore-purchases"]').text()).toBe(`Restore purchases${RESTORE_DETAIL}`)
  expectNoNotice()
}

function payForOtherIdentity(store: PlayStore): void {
  store.pay('invented-paid')
  store.acknowledge('invented-paid')
}

const findPlans = (app: VueWrapper) => app.findAll('[data-testid="plan"]')

const listPlans = (app: VueWrapper): string[] => findPlans(app).map((row) => row.text())

const has = (app: VueWrapper, testId: string): boolean => app.find(`[data-testid="${testId}"]`).exists()

const readPage = (): string => document.body.textContent

const listReports = (core: PhoneCore): readonly object[] => core.getRequests('ReportStorePurchase')

const createReport = (purchaseToken: string) => ({ store: 'googlePlay', purchaseToken })

const readThanks = (app: VueWrapper): string => app.find('[data-testid="subscription-thanks"]').text()

async function closeThanks(app: VueWrapper): Promise<void> {
  expect(readThanks(app)).toContain('You now have the Plus plan')
  await tap('Done')
  expect(has(app, 'subscription-thanks')).toBe(false)
}

async function subscribeToPlus(): Promise<void> {
  await tap(/^Plus/)
  await tap('Subscribe')
}

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

async function returnToApp(): Promise<void> {
  setVisibility('hidden')
  setVisibility('visible')
  await flushPromises()
}

async function tellOfChange(store: PlayStore): Promise<void> {
  store.tellOfChange()
  await flushPromises()
}

function expectNoNotice(): void {
  expect(listNoticeTitles(readPage())).toEqual([])
}

beforeEach(() => {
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

describe('the plans', () => {
  it('have the order and the names of the server, and the prices and the saving of Google', async () => {
    const { app } = await openSubscription()

    expect(listPlans(app)).toEqual([
      expect.stringMatching(/^Light.*6,00 €per month$/),
      expect.stringMatching(/^Plus.*14,00 €per month$/),
      expect.stringMatching(/^Max.*30,00 €per month$/),
      expect.stringMatching(/^Ultra.*60,00 €per month$/),
    ])
    expect(app.text()).toContain('Save 25%')
    expect(app.text()).not.toContain('$')
  })

  it('say no saving when the prices are in different currencies', async () => {
    const { app } = await openSubscription({}, { offers: MIXED_OFFERS })

    expect(findPlans(app)).toHaveLength(4)
    expect(app.text()).not.toContain('Save ')

    await app.get('[role="radio"][value="yearly"]').trigger('click')
    expect(listPlans(app)[0]).toMatch(/^Light.*54,00 CHFper year$/)
    expect(app.text()).not.toContain('Save ')
  })

  it('leave out a plan without an offer and one that is not sold in Google Play', async () => {
    const plans = PLANS.map((one) => (one.id === 'max-month' ? { ...one, storeProducts: [] } : one))
    const offers = PLAY_OFFERS.filter((one) => one.productId !== 'light' || one.basePlanId !== 'monthly')

    const { app } = await openSubscription({ plans: { plans } }, { offers })

    expect(listPlans(app)).toEqual([expect.stringMatching(/^Plus/), expect.stringMatching(/^Ultra/)])
  })

  it.each([
    ['offers', 'holdOffers'],
    ['purchases of the Google account', 'holdPurchases'],
  ] as const)('have a placeholder in their place while the %s load', async (_answer, holdAnswer) => {
    const { app, store } = await startPhone()
    const reads = store.countCalls('getPurchases')
    const answer = store[holdAnswer]()
    await openSettings('subscription')
    expect(store.countCalls('getOffers')).toBe(1)
    expect(store.countCalls('getPurchases')).toBe(reads + 1)
    expect(has(app, 'plans-placeholder')).toBe(true)
    expect(findPlans(app)).toHaveLength(0)
    expectNoNotice()

    answer()
    await flushPromises()

    expect(has(app, 'plans-placeholder')).toBe(false)
    expectPlansOffered(app)
  })

  it('say the price of Google again before the purchase', async () => {
    await openSubscription()

    await tap(/^Plus/)

    expect(document.querySelector('[role="dialog"]')?.textContent).toContain('14,00 € / month, renewed automatically')
  })

  it('have no row that changes the plan', async () => {
    const { app } = await openSubscription()

    expect(app.text()).toContain('Your vaults on all your devices, with the Numen agent and dictation.')
    expect(app.text()).not.toContain('Change the plan any time')
    expect(app.text()).not.toContain('Change plan')
  })
})

describe('an expired subscription', () => {
  it('can be bought again', async () => {
    const { app } = await openSubscription({ subscription: createSubscription('readOnly') })
    expect(findPlans(app)).toHaveLength(4)

    await subscribeToPlus()

    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
    expect(findPlans(app)).toHaveLength(0)
  })
})

describe('a purchase', () => {
  it('goes from the tap to the shown plan, with the purchaser id of the server given to Google', async () => {
    const { app, core, store } = await openSubscription()
    const usageReads = core.countCalls('GetUsage')

    await subscribeToPlus()

    expect(core.getRequests('PrepareStorePurchase')).toEqual([{ plan: 'plus-month', store: 'googlePlay' }])
    expect(store.requests).toEqual([{ productId: 'plus', basePlanId: 'monthly', purchaserId: PURCHASER }])
    expect(listReports(core)).toEqual([createReport('invented-token-1')])
    expect(core.countCalls('GetUsage')).toBe(usageReads + 1)
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
    expect(findPlans(app)).toHaveLength(0)
    expectNoNotice()
  })

  it('takes no tap on a plan while it runs', async () => {
    const { app, core, store } = await openSubscription()
    const endDialog = store.holdDialog()
    await subscribeToPlus()
    expect(store.requests).toHaveLength(1)

    for (const row of findPlans(app)) await row.trigger('click')
    expect(document.querySelector('[role="dialog"]')).toBeNull()

    endDialog()
    await flushPromises()
    expect(store.requests).toHaveLength(1)
    expect(core.countCalls('PrepareStorePurchase')).toBe(1)
  })

  it('is dropped when the settings are closed before Google opens', async () => {
    const { core, store } = await openSubscription()
    const prepare = core.hold('PrepareStorePurchase')
    await subscribeToPlus()
    await tap('Back')
    await tap('Back')
    await prepare.answer()

    expect(core.countCalls('PrepareStorePurchase')).toBe(1)
    expect(store.requests).toEqual([])
  })

  it('closed in the dialog of Google leaves the plans without a text, and another one can start', async () => {
    const { app, core, store } = await openSubscription()
    store.state.dialogEnd = 'closes'

    await subscribeToPlus()
    expect(store.requests).toHaveLength(1)
    expect(findPlans(app)).toHaveLength(4)
    expectNoNotice()
    expect(listReports(core)).toEqual([])

    store.state.dialogEnd = 'pays'
    await subscribeToPlus()
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
  })

  it('is reported after a rejected purchase when Google sends a change', async () => {
    const { app, core, store } = await openSubscription()
    store.state.dialogEnd = 'failed'
    await subscribeToPlus()
    expectInPlaceOfPlans(app, UNKNOWN_REASON)

    store.pay('invented-late')
    await tellOfChange(store)

    expect(listReports(core)).toEqual([createReport('invented-late')])
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
    expectNoNotice()
  })

  it('is not made while a paid one was not reported: that one is reported in its place', async () => {
    const { app, core, store } = await openSubscription()
    store.pay('invented-paid')

    await subscribeToPlus()

    expect(listReports(core)).toEqual([createReport('invented-paid')])
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
  })
})

describe('the thanks for a purchase', () => {
  it('name the plan, what it gives and the date it renews, and Done closes them', async () => {
    const { app } = await openSubscription()

    await subscribeToPlus()

    for (const text of ['Thank you', 'All your devices', 'Numen agent', 'Dictation', '20 GB', '5× usage', 'Renews ']) {
      expect(readThanks(app)).toContain(text)
    }
    expect(app.find('button[aria-label="Back"]').exists()).toBe(false)
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
    await tap('Back')
    expect(has(app, 'settings-subscription')).toBe(true)
  })

  it('are not shown for a restored purchase', async () => {
    const { app, core, store } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    answerRestore(core, store, { 'invented-paid': PLUS_IN_PLAY })

    await restorePurchases()

    expect(has(app, 'subscription-thanks')).toBe(false)
    expect(readPlan(app)).toBe('Plus')
  })

  it('are not shown when the subscription could not be read after the purchase', async () => {
    const { app, core, store } = await openSubscription()
    core.state.storePurchase = {
      ...core.state.storePurchase,
      report: (purchaseToken) => {
        store.acknowledge(purchaseToken)
        return { subscription: PLUS_IN_PLAY }
      },
    }

    await subscribeToPlus()

    expect(has(app, 'subscription-thanks')).toBe(false)
  })

  it('are not shown with the plan known before when the subscription could not be read again', async () => {
    const { app, core, store } = await startPhone({ subscription: PLUS_IN_PLAY })
    await openSettings('subscription')
    core.state.storePurchase = {
      ...core.state.storePurchase,
      report: (purchaseToken) => {
        store.acknowledge(purchaseToken)
        core.state.subscription = NO_NETWORK
        return { subscription: PLUS_IN_PLAY }
      },
    }
    store.pay('invented-paid')

    await returnToApp()

    expect(listReports(core)).toEqual([createReport('invented-paid')])
    expect(has(app, 'subscription-thanks')).toBe(false)
    expect(readPlan(app)).toBe('Plus')
  })

  it('lead to the subscription when a purchase is confirmed on another page of the settings', async () => {
    const { app, store } = await startPhone()
    await openSettings('appearance')
    store.pay('invented-paid')

    await returnToApp()

    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
  })

  it('are not shown over another screen when a purchase is confirmed outside the settings', async () => {
    const { app, store } = await startPhone()
    store.pay('invented-paid')

    await returnToApp()

    expect(has(app, 'subscription-thanks')).toBe(false)
  })
})

describe('a purchase for an identity without a backup', () => {
  it('opens Google Play from the tap and shows the bought plan', async () => {
    const { app, store } = await openSubscription({ identity: NOT_BACKED_UP })

    await subscribeToPlus()

    expect(store.requests).toEqual([{ productId: 'plus', basePlanId: 'monthly', purchaserId: PURCHASER }])
    expect(findSheet()).toBeNull()
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
  })
})

describe('a purchase that is not possible', () => {
  it.each(PLAY_FAILURES)('has its reason in place of the plans when the offers fail with %s', async (failure, notice) => {
    const { app } = await openSubscription({}, { failure })

    expectInPlaceOfPlans(app, notice)
  })

  it('says that Google does not offer the subscription when no plan has an offer', async () => {
    const { app } = await openSubscription({}, { offers: [] })

    expectInPlaceOfPlans(app, NOT_OFFERED)
  })

  it.each(PLAY_FAILURES)('has its reason in place of the plans when Google refuses it with %s', async (failure, notice) => {
    const { app, core, store } = await openSubscription()
    store.state.dialogEnd = failure

    await subscribeToPlus()

    expectInPlaceOfPlans(app, notice)
    expect(listReports(core)).toEqual([])
  })

  it('has the reason of Google when the purchases of the Google account cannot be read', async () => {
    const { app, core, store } = await openSubscription()
    store.state.failure = 'noConnection'

    await subscribeToPlus()

    expectInPlaceOfPlans(app, NO_CONNECTION)
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
  })

  it('has the reason of Google when the offers load and the purchases do not', async () => {
    const { app, store } = await startPhone()
    store.state.purchasesFailure = 'noConnection'

    await openSettings('subscription')

    expectInPlaceOfPlans(app, NO_CONNECTION)
  })

  it('has the text of Numen Account when its server does not prepare it, and Google does not open', async () => {
    const { app, core, store } = await openSubscription()
    core.state.storePurchase = { ...core.state.storePurchase, prepare: () => NO_NETWORK }

    await subscribeToPlus()

    expectInPlaceOfPlans(app, SERVER_FAILED)
    expect(store.requests).toEqual([])
  })

  it('has the reason of the last try when the app is shown again', async () => {
    const { app, store } = await openSubscription({}, { failure: 'noConnection' })
    store.state.failure = 'billingUnavailable'

    await returnToApp()

    expectInPlaceOfPlans(app, BILLING_UNAVAILABLE)
  })

  it.each([
    ['on the return to the app', returnToApp],
    [
      'when the page opens again',
      async () => {
        await tap('Back')
        await tapTestId('settings-subscription')
      },
    ],
  ])('becomes possible %s, which loads the offers again', async (_when, comeBack) => {
    const { app, store } = await openSubscription({}, { failure: 'noConnection' })
    expectInPlaceOfPlans(app, NO_CONNECTION)
    store.state.failure = undefined

    await comeBack()

    expect(findPlans(app)).toHaveLength(4)
    expectNoNotice()
  })
})

describe('a paid purchase the server did not answer', () => {
  it('has its text in place of the plans until a report is answered on a return to the app', async () => {
    const { app, core, store } = await openSubscription()
    failReport(core)

    await subscribeToPlus()
    expectInPlaceOfPlans(app, NOT_CONFIRMED)
    await returnToApp()
    expectInPlaceOfPlans(app, NOT_CONFIRMED)

    core.state.storePurchase = createSaleAnswers(core, store)
    await returnToApp()

    expect(new Set(listReports(core).map((one) => JSON.stringify(one))).size).toBe(1)
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
    expectNoNotice()
  })

  it('has its text and no plans also after a restart', async () => {
    const { core, store } = await openSubscription()
    failReport(core)
    await subscribeToPlus()

    const app = await startApp(core, store)
    await openSettings('subscription')

    expectInPlaceOfPlans(app, NOT_CONFIRMED)
  })
})

describe('an identity that has a subscription', () => {
  it('bought elsewhere meanwhile sees it, and Google does not open', async () => {
    const { app, core, store } = await openSubscription()
    core.state.storePurchase = {
      ...core.state.storePurchase,
      prepare: () => {
        core.state.subscription = MAX_ON_WEBSITE
        return NO_NETWORK
      },
    }

    await subscribeToPlus()

    expect(core.countCalls('PrepareStorePurchase')).toBe(1)
    expect(store.requests).toEqual([])
    expect(readPlan(app)).toBe('Max')
    expect(findPlans(app)).toHaveLength(0)
    expectNoNotice()
  })

  it('bought by another payment at the same moment sees that one', async () => {
    const { app, core } = await openSubscription()
    refuseReport(core, 'alreadySubscribed', MAX_ON_WEBSITE)

    await subscribeToPlus()

    expect(listReports(core)).toHaveLength(1)
    expect(readPlan(app)).toBe('Max')
    expect(findPlans(app)).toHaveLength(0)
    expectNoNotice()
  })

  it.each([
    ['bought on the website', MAX_ON_WEBSITE],
    ['whose payment failed', { ...createSubscription('grace'), store: 'googlePlay', isPaymentFailed: true }],
    ['on hold', { ...createSubscription('readOnly'), store: 'googlePlay', isPaymentFailed: true }],
  ])('%s sees no plans and no text', async (_kind, subscription) => {
    const { app } = await openSubscription({ subscription })

    expect(app.text()).toContain('Current plan')
    expect(findPlans(app)).toHaveLength(0)
    expect(app.text()).not.toMatch(/website|numen\.md/i)
    expectNoNotice()
  })
})

describe('a Google account that pays for another identity', () => {
  it('is offered the move when the page opens, without a call to the account server', async () => {
    const { app, core } = await openSubscription({}, { purchases: [PAID_BEFORE] })

    expectMoveOffered(app)
    for (const method of ['ReportStorePurchase', 'PrepareStorePurchase', 'RestoreStorePurchase']) {
      expect(core.countCalls(method)).toBe(0)
    }
  })

  it('is offered the move after a return to the app, until Google lists no purchase', async () => {
    const { app, store } = await openSubscription()
    expectPlansOffered(app)
    payForOtherIdentity(store)
    await returnToApp()
    expectMoveOffered(app)

    store.state.purchases = []
    await returnToApp()

    expectPlansOffered(app)
  })

  it('is offered the move when the subscription of the identity expired', async () => {
    const subscription = createSubscription('readOnly')
    const { app } = await openSubscription({ subscription }, { purchases: [PAID_BEFORE] })

    expectMoveOffered(app)
  })

  it('is offered the move when Google offers no plan', async () => {
    const { app } = await openSubscription({}, { purchases: [PAID_BEFORE], offers: [] })

    expectMoveOffered(app)
  })

  it('sees the reason of Google when the offers fail', async () => {
    const { app, store } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    store.state.failure = 'noConnection'

    await returnToApp()

    expectInPlaceOfPlans(app, NO_CONNECTION)
  })

  it('buys nothing when it paid after the plans were loaded', async () => {
    const { app, core, store } = await openSubscription()
    payForOtherIdentity(store)

    await subscribeToPlus()

    expectMoveOffered(app)
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
  })

  it('is offered the move while Google lists a purchase the server refused as not acknowledged', async () => {
    const { app, core, store } = await openSubscription()
    refuseReport(core, 'otherIdentity')
    store.pay('invented-paid')
    await subscribeToPlus()
    expectMoveOffered(app)

    await returnToApp()

    expectMoveOffered(app)
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
  })

  it('shows no plans of the identity before while the offers load for a new one', async () => {
    const { app, core, store } = await openSubscription({ identity: NOT_BACKED_UP })
    expectPlansOffered(app)
    await tap('Back')
    payForOtherIdentity(store)
    const answer = store.holdOffers()

    await tapTestId('settings-account')
    await tap(/^Restore from words/)
    await tap('Replace')
    await app.get('textarea').setValue(COMPUTER_WORDS.join(' '))
    await tap('Restore')
    while (!has(app, 'settings-subscription')) await tap('Back')
    await tapTestId('settings-subscription')
    expect(core.state.identity).not.toEqual(NOT_BACKED_UP)
    expect(has(app, 'plans-placeholder')).toBe(true)
    expect(findPlans(app)).toHaveLength(0)

    answer()
    await flushPromises()

    expectMoveOffered(app)
  })
})

describe('an acknowledged purchase of this identity', () => {
  it('leaves the plans in place until its subscription is read', async () => {
    const { app, core, store } = await openSubscription()
    store.pay('invented-paid')
    const subscription = core.hold('GetSubscription')
    await returnToApp()
    expect(listReports(core)).toEqual([createReport('invented-paid')])
    await returnToApp()
    expect(store.state.purchases).toEqual([expect.objectContaining({ isAcknowledged: true })])
    expectPlansOffered(app)

    await subscription.answer()

    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
    expect(has(app, 'restore-purchases')).toBe(false)
    expectNoNotice()
  })
})

describe('a phone without an identity', () => {
  it('has no plans, and the row that creates one opens the Account page', async () => {
    const { app } = await openSubscription({ identity: undefined })
    expect(findPlans(app)).toHaveLength(0)
    expectNoNotice()

    await tap(/^Create identity/)

    expect(has(app, 'restore-from-words')).toBe(true)
  })
})

describe('a paid purchase that was not reported', () => {
  it('is reported at the start, and the subscription and the usage are read again', async () => {
    const store = createPlayStore({ purchases: [PAID] })
    const core = createPhoneCore({ subscription: NO_SUBSCRIPTION })
    core.state.storePurchase = createSaleAnswers(core, store)
    const report = core.hold('ReportStorePurchase')
    await startApp(core, store)
    expect(listReports(core)).toEqual([createReport('invented-paid')])
    const usageReads = core.countCalls('GetUsage')
    const subscriptionReads = core.countCalls('GetSubscription')
    expect(subscriptionReads).toBe(1)

    await report.answer()

    expect(core.countCalls('GetSubscription')).toBeGreaterThan(subscriptionReads)
    expect(core.countCalls('GetUsage')).toBe(usageReads + 1)
  })

  it.each([
    ['on the return to the app', (_store: PlayStore) => returnToApp()],
    ['when Google tells of a change', tellOfChange],
  ])('is reported %s', async (_when, trigger) => {
    const { core, store } = await startPhone()
    store.pay('invented-paid')

    await trigger(store)

    expect(listReports(core)).toEqual([createReport('invented-paid')])
  })

  it('is reported once for triggers at the same moment, and again after a report that failed', async () => {
    const { core, store } = await startPhone()
    failReport(core)
    const report = core.hold('ReportStorePurchase')
    store.pay('invented-paid')

    setVisibility('hidden')
    setVisibility('visible')
    store.tellOfChange()
    await flushPromises()
    await tellOfChange(store)
    expect(listReports(core)).toHaveLength(1)

    await report.answer()
    await returnToApp()
    expect(listReports(core)).toHaveLength(2)
  })

  it('is reported once by the purchase and a trigger at the same moment', async () => {
    const { app, core, store } = await openSubscription()
    // Google lists the purchase as not acknowledged for as long as the server works on the report.
    const report = core.hold('ReportStorePurchase')
    core.state.storePurchase = {
      ...core.state.storePurchase,
      report: () => {
        core.state.subscription = PLUS_IN_PLAY
        return { subscription: PLUS_IN_PLAY }
      },
    }
    await subscribeToPlus()
    await returnToApp()
    await tellOfChange(store)
    expect(listReports(core)).toEqual([createReport('invented-token-1')])

    await report.answer()

    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
  })

  it('is each reported when there are two', async () => {
    const { core } = await startPhone({}, { purchases: [PAID, { ...PAID, purchaseToken: 'invented-second' }] })

    expect(listReports(core)).toHaveLength(2)
    expect(listReports(core)).toEqual(
      expect.arrayContaining([createReport('invented-paid'), createReport('invented-second')]),
    )
  })
})

describe('the check of the purchases', () => {
  it('listens to Google before it reads the purchases for the first time', async () => {
    const { store } = await startPhone()

    const watched = store.calls.filter((one) => one !== 'getOffers')
    expect(watched).toEqual(['addListener purchasesChanged', 'getPurchases'])
  })

  it.each([
    ['none', []],
    ['one the server confirmed', [PAID_BEFORE]],
  ])('asks the account server nothing when there is %s', async (_kind, purchases) => {
    const { core, store } = await startPhone({}, { purchases })
    await returnToApp()
    await tellOfChange(store)
    expect(store.countCalls('getPurchases')).toBe(3)

    expect(core.countCalls('GetSubscription')).toBe(1)
    for (const method of ['ReportStorePurchase', 'PrepareStorePurchase', 'ListPlans']) {
      expect(core.countCalls(method)).toBe(0)
    }
  })

  it('ends with the application', async () => {
    const { store } = await startPhone()
    closeApps()
    await flushPromises()

    await returnToApp()
    await tellOfChange(store)

    expect(store.countCalls('getPurchases')).toBe(1)
  })
})

describe('the row that restores a purchase', () => {
  it.each([
    ['without a subscription', { subscription: NO_SUBSCRIPTION }],
    ['with an expired subscription', { subscription: createSubscription('readOnly') }],
    ['without an identity', { identity: undefined }],
  ])('is shown %s', async (_state, setup) => {
    const { app } = await openSubscription(setup)

    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it.each([
    ['active', MAX_ON_WEBSITE],
    ['cancelled', createSubscription('active', true)],
    ['in its grace period', createSubscription('grace')],
    ['on hold', PLUS_ON_HOLD],
  ])('is not shown with a subscription that is %s', async (_state, subscription) => {
    const { app } = await openSubscription({ subscription }, { purchases: [PAID_BEFORE] })

    expect(app.text()).toContain('Current plan')
    expect(has(app, 'restore-purchases')).toBe(false)
  })

  it.each([
    'noConnection',
    'billingUnavailable',
    'failed',
  ] as const)('is not shown while Google Play fails with %s, and is back on the return to the app', async (failure) => {
    const { app, store } = await openSubscription({}, { failure })
    expect(has(app, 'restore-purchases')).toBe(false)
    store.state.failure = undefined

    await returnToApp()

    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it('is not shown before the subscription is known', async () => {
    const core = createPhoneCore({ subscription: NO_SUBSCRIPTION })
    const subscription = core.hold('GetSubscription', 'ListPlans')
    const app = await startApp(core, createPlayStore())
    await openSettings('subscription')
    expect(has(app, 'subscription-placeholder')).toBe(true)
    expect(has(app, 'restore-purchases')).toBe(false)

    await subscription.answer()

    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it('opens the Account page on a phone without an identity', async () => {
    const { app, core } = await openSubscription({ identity: undefined }, { purchases: [PAID_BEFORE] })

    await restorePurchases()

    expect(has(app, 'restore-from-words')).toBe(true)
    expect(getRestoreRequests(core)).toEqual([])
  })
})

describe('a restore', () => {
  it('goes from the tap to the shown plan, and asks for no backup', async () => {
    const { app, core, store } = await openSubscription({ identity: NOT_BACKED_UP }, { purchases: [PAID_BEFORE] })
    answerRestore(core, store, { 'invented-paid': PLUS_IN_PLAY })
    const usageReads = core.countCalls('GetUsage')

    await restorePurchases()

    expect(getRestoreRequests(core)).toEqual([createReport('invented-paid')])
    expect(readPlan(app)).toBe('Plus')
    expect(findPlans(app)).toHaveLength(0)
    expect(core.countCalls('GetUsage')).toBe(usageReads + 1)
    expect(findSheet()).toBeNull()
    expectNoNotice()
  })

  it('moves the subscription that stopped a purchase', async () => {
    const { app, core, store } = await openSubscription()
    answerRestore(core, store, { 'invented-paid': PLUS_IN_PLAY })
    payForOtherIdentity(store)
    await subscribeToPlus()
    expectMoveOffered(app)

    await restorePurchases()

    expect(readPlan(app)).toBe('Plus')
    expectNoNotice()
  })

  it('moves a purchase that the server has not confirmed', async () => {
    const report = () => ({ subscription: { hasIdentity: false, phase: '' }, error: 'otherIdentity' })
    const storePurchase = { prepare: () => NO_NETWORK, report }
    const { app, core, store } = await openSubscription({ storePurchase }, { purchases: [PAID] })
    answerRestore(core, store, { 'invented-paid': PLUS_IN_PLAY })
    expect(readPlan(app)).toBe('')

    await restorePurchases()

    expect(getRestoreRequests(core)).toEqual([createReport('invented-paid')])
    expect(readPlan(app)).toBe('Plus')
  })

  it('of a subscription on hold shows the failed payment and the row that updates it', async () => {
    const { app, core, store } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    answerRestore(core, store, { 'invented-paid': PLUS_ON_HOLD })

    await restorePurchases()

    expect(app.text()).toContain('Payment failed')
    expect(app.text()).toContain('Update payment method')
    expect(findPlans(app)).toHaveLength(0)
  })

  it('tries the newest purchase first, passes ended and unknown ones, and stops at the first that moves', async () => {
    const purchases = [
      { ...PAID_BEFORE, purchaseToken: 'invented-third', purchasedAt: 2 },
      { ...PAID_BEFORE, purchaseToken: 'invented-first', purchasedAt: 4 },
      { ...PAID_BEFORE, purchaseToken: 'invented-fourth', purchasedAt: 1 },
      { ...PAID_BEFORE, purchaseToken: 'invented-second', purchasedAt: 3 },
    ]
    const { app, core, store } = await openSubscription({}, { purchases })
    answerRestore(core, store, {
      'invented-first': 'ended',
      'invented-second': 'unknownPurchase',
      'invented-third': PLUS_IN_PLAY,
      'invented-fourth': MAX_ON_WEBSITE,
    })

    await restorePurchases()

    expect(getRestoreRequests(core)).toEqual(['invented-first', 'invented-second', 'invented-third'].map(createReport))
    expect(readPlan(app)).toBe('Plus')
    expectNoNotice()
  })

  it('runs once for two taps, and again for a tap after it ended', async () => {
    const { app, core, store } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    answerRestore(core, store, { 'invented-paid': 'ended' })
    const restore = core.hold('RestoreStorePurchase')

    await restorePurchases()
    await restorePurchases()
    expect(getRestoreRequests(core)).toHaveLength(1)

    await restore.answer()
    expect(getRestoreRequests(core)).toHaveLength(1)
    expectRestoreSheet(NOT_FOUND)

    answerRestore(core, store, { 'invented-paid': PLUS_IN_PLAY })
    await restorePurchases()
    expect(getRestoreRequests(core)).toHaveLength(2)
    expect(readPlan(app)).toBe('Plus')
    expectNoNotice()
  })

  it('is never made by a start, a return, a change in Google Play or a purchase', async () => {
    const { core, store } = await openSubscription()
    answerRestore(core, store, { 'invented-paid': PLUS_IN_PLAY })
    payForOtherIdentity(store)

    await subscribeToPlus()
    await returnToApp()
    await tellOfChange(store)
    await startApp(core, store)

    expect(getRestoreRequests(core)).toEqual([])
  })
})

describe('a restore that moves nothing', () => {
  it.each([
    ['Google lists no purchase', [], {}],
    ['every purchase ended', [PAID_BEFORE, { ...PAID_BEFORE, purchaseToken: 'invented-second' }], { 'invented-paid': 'ended', 'invented-second': 'ended' }],
    ['the store does not know the purchase', [PAID_BEFORE], { 'invented-paid': 'unknownPurchase' }],
  ])('says in a sheet that there is no subscription when %s', async (_reason, purchases, answers) => {
    const { core, store } = await openSubscription({}, { purchases })
    answerRestore(core, store, answers)

    await restorePurchases()

    expect(getRestoreRequests(core)).toHaveLength(purchases.length)
    expectRestoreSheet(NOT_FOUND)
  })

  it('says the text of Numen Account when the server is away, and tries no other purchase', async () => {
    const purchases = [3, 2, 1].map((purchasedAt) => ({ ...PAID_BEFORE, purchaseToken: `invented-${String(purchasedAt)}`, purchasedAt }))
    const { core, store } = await openSubscription({}, { purchases })
    answerRestore(core, store, { 'invented-3': 'ended', 'invented-2': NO_NETWORK, 'invented-1': PLUS_IN_PLAY })

    await restorePurchases()

    expect(getRestoreRequests(core)).toEqual(['invented-3', 'invented-2'].map(createReport))
    expectRestoreSheet(SERVER_FAILED)
  })

  it.each(PLAY_FAILURES)('says why Google Play failed with %s, and asks the account server nothing', async (failure, notice) => {
    const { core, store } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    store.state.failure = failure

    await restorePurchases()

    expectRestoreSheet(notice)
    expect(getRestoreRequests(core)).toEqual([])
  })

  it('leaves the move offered when Numen Account did not answer', async () => {
    const { app } = await openSubscription({}, { purchases: [PAID_BEFORE] })

    await restorePurchases()
    expectRestoreSheet(SERVER_FAILED)
    await tap('OK')

    expectMoveOffered(app)
  })

  it('shows nothing about the restore after the sheet is closed', async () => {
    const { app } = await openSubscription()
    await restorePurchases()
    expectRestoreSheet(NOT_FOUND)

    await tap('OK')

    expect(findSheet()).toBeNull()
    expect(findPlans(app)).toHaveLength(4)
    expectNoNotice()
  })

  it('replaces the notice of the purchase before it', async () => {
    const { app, core } = await openSubscription()
    core.state.storePurchase = { ...core.state.storePurchase, prepare: () => NO_NETWORK }
    await subscribeToPlus()
    expectInPlaceOfPlans(app, SERVER_FAILED)

    await restorePurchases()
    expectRestoreSheet(NOT_FOUND)
    await tap('OK')

    expectPlansOffered(app)
  })
})

describe('a restore and what the page shows already', () => {
  it('of an identity that got a subscription elsewhere meanwhile shows that one and no sheet', async () => {
    const purchases = [{ ...PAID_BEFORE, purchasedAt: 2 }, { ...PAID_BEFORE, purchaseToken: 'invented-second', purchasedAt: 1 }]
    const { app, core } = await openSubscription({}, { purchases })
    core.state.restorePurchase = () => {
      core.state.subscription = MAX_ON_WEBSITE
      return { subscription: { hasIdentity: false, phase: '' }, error: 'alreadySubscribed' }
    }

    await restorePurchases()

    expect(getRestoreRequests(core)).toEqual([createReport('invented-paid')])
    expect(readPlan(app)).toBe('Max')
    expect(has(app, 'restore-purchases')).toBe(false)
    expect(findSheet()).toBeNull()
    expectNoNotice()
  })

  it('has the text of Numen Account when the subscription got elsewhere cannot be read', async () => {
    const { core } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    core.state.restorePurchase = () => {
      core.state.subscription = NO_NETWORK
      return { subscription: { hasIdentity: false, phase: '' }, error: 'alreadySubscribed' }
    }

    await restorePurchases()

    expectRestoreSheet(SERVER_FAILED)
  })

  it('removes the text of a purchase that is not confirmed, also when the subscription cannot be read', async () => {
    const { app, core } = await openSubscription()
    failReport(core)
    await subscribeToPlus()
    expectInPlaceOfPlans(app, NOT_CONFIRMED)
    core.state.restorePurchase = () => {
      core.state.subscription = NO_NETWORK
      return { subscription: PLUS_IN_PLAY }
    }

    await restorePurchases()

    expect(getRestoreRequests(core)).toEqual([createReport('invented-token-1')])
    expectNoNotice()
  })
})

describe('a restore and a purchase', () => {
  it('do not run together: no plan takes a tap during a restore', async () => {
    const { app, core, store } = await openSubscription()
    store.pay('invented-paid')
    answerRestore(core, store, { 'invented-paid': 'ended' })
    const restore = core.hold('RestoreStorePurchase')
    await restorePurchases()

    expect(findPlans(app)).toHaveLength(4)
    for (const row of findPlans(app)) await row.trigger('click')
    expect(document.querySelector('[role="dialog"]')).toBeNull()

    await restore.answer()
    await tap('OK')
    await tap(/^Plus/)
    expect(findSheet()?.textContent).toContain('renewed automatically')
  })

  it('do not run together: the row takes no tap during a purchase', async () => {
    const { app, core, store } = await openSubscription()
    const endDialog = store.holdDialog()
    await subscribeToPlus()
    const reads = store.countCalls('getPurchases')

    await restorePurchases()
    expect(store.countCalls('getPurchases')).toBe(reads)

    endDialog()
    await flushPromises()
    expect(getRestoreRequests(core)).toEqual([])
    await closeThanks(app)
    expect(readPlan(app)).toBe('Plus')
  })
})

describe('a restore the person leaves', () => {
  it.each([
    [
      'the settings are closed',
      async () => {
        await tap('Back')
        await tap('Back')
      },
    ],
    [
      'the identity is deleted',
      async () => {
        await tap('Back')
        await tapTestId('settings-account')
        await tap(/^Delete identity/)
        await tap('Delete')
      },
    ],
  ])('tries no other purchase after %s', async (_way, leave) => {
    const purchases = [{ ...PAID_BEFORE, purchasedAt: 2 }, { ...PAID_BEFORE, purchaseToken: 'invented-second', purchasedAt: 1 }]
    const { core, store } = await openSubscription({}, { purchases })
    answerRestore(core, store, { 'invented-paid': 'ended', 'invented-second': PLUS_IN_PLAY })
    const restore = core.hold('RestoreStorePurchase')
    await restorePurchases()

    await leave()
    await restore.answer()

    expect(getRestoreRequests(core)).toEqual([createReport('invented-paid')])
    expectNoNotice()
  })
})
