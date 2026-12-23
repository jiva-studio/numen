/**
 * Buying the subscription in Google Play in the whole application, and the purchases the account server has not heard
 * of. The native half, Google Play (`playStore.ts`), the preferences of the phone and the core behind `fetch` are stood
 * in for; a restart is a new application over the same preferences.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { RECOVERY_WORDS } from '@/shared/testing/identityCore'
import { openSettings, tap, tapTestId } from '@/testing/settings/appScreen'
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
    checkScreenLock: async () => undefined,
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

const NOT_SOLD = "Subscriptions can't be bought on this phone right now."
const NOT_CONFIRMED = 'Paid. The subscription is not confirmed yet; Numen tries again by itself.'
const PAYS_FOR_OTHER =
  'This Google account already pays for the subscription of another identity. "Restore purchases" moves it here.'
const BACKUP_FIRST = 'Back up your identity first'
const BACKUP_FIRST_TEXT =
  'Numen Sync and subscriptions belong to your identity. Without a backup, losing this device loses them.'

const PURCHASER = 'invented-purchaser'
const NO_SUBSCRIPTION = createSubscription('none')
const PLUS_IN_PLAY = { ...createSubscription('active'), plan: 'plus-month', role: 'owner', store: 'googlePlay' }
const MAX_ON_WEBSITE = { ...createSubscription('active'), plan: 'max-month', role: 'owner', store: 'website' }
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

const findPlans = (app: VueWrapper) => app.findAll('[data-testid="plan"]')

const listPlans = (app: VueWrapper): string[] => findPlans(app).map((row) => row.text())

const has = (app: VueWrapper, testId: string): boolean => app.find(`[data-testid="${testId}"]`).exists()

const readPage = (): string => document.body.textContent

const listReports = (core: PhoneCore): readonly object[] => core.getRequests('ReportStorePurchase')

const createReport = (purchaseToken: string) => ({ store: 'googlePlay', purchaseToken })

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

async function checkThreeWords(app: VueWrapper): Promise<void> {
  await tap('Written down')
  const fields = app.findAll('[data-testid^="check-word-"]')
  expect(fields).toHaveLength(3)
  for (const field of fields) {
    const position = Number(field.attributes('data-testid')?.replace('check-word-', ''))
    const input = field.element instanceof HTMLInputElement ? field : field.get('input')
    await input.setValue(RECOVERY_WORDS[position - 1])
  }
  await tap('Continue')
}

function expectNoText(): void {
  for (const text of [NOT_SOLD, NOT_CONFIRMED, PAYS_FOR_OTHER]) expect(readPage()).not.toContain(text)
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
      expect.stringMatching(/^Light.*6,00 € \/ month$/),
      expect.stringMatching(/^Plus.*14,00 € \/ month$/),
      expect.stringMatching(/^Max.*30,00 € \/ month$/),
      expect.stringMatching(/^Ultra.*60,00 € \/ month$/),
    ])
    expect(app.text()).toContain('Save 25%')
    expect(app.text()).not.toContain('$')
  })

  it('say no saving when the prices are in different currencies', async () => {
    const { app } = await openSubscription({}, { offers: MIXED_OFFERS })

    expect(findPlans(app)).toHaveLength(4)
    expect(app.text()).not.toContain('Save ')
  })

  it('leave out a plan without an offer and one that is not sold in Google Play', async () => {
    const plans = PLANS.map((one) => (one.id === 'max-month' ? { ...one, storeProducts: [] } : one))
    const offers = PLAY_OFFERS.filter((one) => one.productId !== 'light' || one.basePlanId !== 'monthly')

    const { app } = await openSubscription({ plans: { plans } }, { offers })

    expect(listPlans(app)).toEqual([expect.stringMatching(/^Plus/), expect.stringMatching(/^Ultra/)])
  })

  it('have a placeholder in their place while the offers load', async () => {
    const { app, store } = await startPhone()
    const answer = store.holdOffers()
    await openSettings('subscription')
    expect(has(app, 'plans-placeholder')).toBe(true)
    expect(findPlans(app)).toHaveLength(0)
    expectNoText()

    answer()
    await flushPromises()

    expect(has(app, 'plans-placeholder')).toBe(false)
    expect(findPlans(app)).toHaveLength(4)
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

    expect(app.text()).toContain('Plus monthly')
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
    expect(app.text()).toContain('Plus monthly')
    expect(findPlans(app)).toHaveLength(0)
    expect(core.countCalls('GetUsage')).toBe(usageReads + 1)
    expectNoText()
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
    expectNoText()
    expect(listReports(core)).toEqual([])

    store.state.dialogEnd = 'pays'
    await subscribeToPlus()
    expect(app.text()).toContain('Plus monthly')
  })

  it('is reported after a rejected purchase when Google sends a change', async () => {
    const { app, core, store } = await openSubscription()
    store.state.dialogEnd = 'fails'
    await subscribeToPlus()
    expect(app.text()).toContain(NOT_SOLD)

    store.pay('invented-late')
    await tellOfChange(store)

    expect(listReports(core)).toEqual([createReport('invented-late')])
    expect(app.text()).toContain('Plus monthly')
    expectNoText()
  })

  it('is not made while a paid one was not reported: that one is reported in its place', async () => {
    const { app, core, store } = await openSubscription()
    store.pay('invented-paid')

    await subscribeToPlus()

    expect(listReports(core)).toEqual([createReport('invented-paid')])
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
    expect(app.text()).toContain('Plus monthly')
  })
})

describe('a purchase for an identity without a backup', () => {
  it('asks for the recovery words first and goes on by itself after them', async () => {
    const { app, core, store } = await openSubscription({ identity: NOT_BACKED_UP })

    await subscribeToPlus()
    expect(readPage()).toContain(BACKUP_FIRST)
    expect(readPage()).toContain(BACKUP_FIRST_TEXT)
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)

    await tap('Check the words')
    expect(app.get('[data-testid="recovery-words"]').text()).toContain(RECOVERY_WORDS[0])
    await checkThreeWords(app)

    expect(store.requests).toEqual([{ productId: 'plus', basePlanId: 'monthly', purchaserId: PURCHASER }])
    expect(app.text()).toContain('Plus monthly')
  })

  it.each([
    ['Cancel in the question', async () => tap('Cancel')],
    [
      'Back from the words',
      async () => {
        await tap('Check the words')
        await tap('Back')
      },
    ],
    [
      'Back from the check',
      async () => {
        await tap('Check the words')
        await tap('Written down')
        await tap('Back')
      },
    ],
  ])('is dropped by %s, also when the words are checked later', async (_way, leave) => {
    const { app, core, store } = await openSubscription({ identity: NOT_BACKED_UP })
    await subscribeToPlus()
    expect(readPage()).toContain(BACKUP_FIRST)

    await leave()
    expect(findPlans(app)).toHaveLength(4)
    await tap('Back')
    await tap(/^Back up your identity/)
    await checkThreeWords(app)

    expect(core.state.identity?.isBackedUp).toBe(true)
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
  })
})

describe('a purchase that is not possible', () => {
  it.each([
    ['Google Play is missing', { isAway: true }],
    ['no plan has an offer', { offers: [] }],
  ])('is said in place of the plans when %s', async (_reason, play) => {
    const { app } = await openSubscription({}, play)

    expect(app.text()).toContain(NOT_SOLD)
    expect(findPlans(app)).toHaveLength(0)
  })

  it.each([
    ['the purchases of the Google account cannot be read', (_core: PhoneCore, store: PlayStore) => {
      store.state.isAway = true
    }],
    ['the account server is away', (core: PhoneCore) => {
      core.state.storePurchase = { ...core.state.storePurchase, prepare: () => NO_NETWORK }
    }],
    ['Google refuses the purchase', (_core: PhoneCore, store: PlayStore) => {
      store.state.dialogEnd = 'fails'
    }],
  ])('is said in place of the plans when %s', async (_reason, breakStep) => {
    const { app, core, store } = await openSubscription()
    breakStep(core, store)

    await subscribeToPlus()

    expect(app.text()).toContain(NOT_SOLD)
    expect(findPlans(app)).toHaveLength(0)
    expect(listReports(core)).toEqual([])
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
    const { app, store } = await openSubscription({}, { isAway: true })
    expect(app.text()).toContain(NOT_SOLD)
    store.state.isAway = false

    await comeBack()

    expect(findPlans(app)).toHaveLength(4)
    expectNoText()
  })
})

describe('a paid purchase the server did not answer', () => {
  it('has its text in place of the plans until a report is answered on a return to the app', async () => {
    const { app, core, store } = await openSubscription()
    failReport(core)

    await subscribeToPlus()
    expect(app.text()).toContain(NOT_CONFIRMED)
    expect(findPlans(app)).toHaveLength(0)
    await returnToApp()
    expect(app.text()).toContain(NOT_CONFIRMED)
    expect(findPlans(app)).toHaveLength(0)

    core.state.storePurchase = createSaleAnswers(core, store)
    await returnToApp()

    expect(new Set(listReports(core).map((one) => JSON.stringify(one))).size).toBe(1)
    expect(app.text()).toContain('Plus monthly')
    expectNoText()
  })

  it('has its text and no plans also after a restart', async () => {
    const { core, store } = await openSubscription()
    failReport(core)
    await subscribeToPlus()

    const app = await startApp(core, store)
    await openSettings('subscription')

    expect(app.text()).toContain(NOT_CONFIRMED)
    expect(findPlans(app)).toHaveLength(0)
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
    expect(app.text()).toContain('Max monthly')
    expect(findPlans(app)).toHaveLength(0)
    expectNoText()
  })

  it('bought by another payment at the same moment sees that one', async () => {
    const { app, core } = await openSubscription()
    refuseReport(core, 'alreadySubscribed', MAX_ON_WEBSITE)

    await subscribeToPlus()

    expect(listReports(core)).toHaveLength(1)
    expect(app.text()).toContain('Max monthly')
    expect(findPlans(app)).toHaveLength(0)
    expectNoText()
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
    expectNoText()
  })
})

describe('a Google account that pays for another identity', () => {
  it('buys nothing and shows the text between the plans and the rows under them', async () => {
    const { app, core, store } = await openSubscription({}, { purchases: [PAID_BEFORE] })

    await subscribeToPlus()

    expect(app.text()).toContain(PAYS_FOR_OTHER)
    expect(findPlans(app)).toHaveLength(4)
    const page = app.text()
    expect(page.indexOf('Ultra')).toBeLessThan(page.indexOf(PAYS_FOR_OTHER))
    expect(page.indexOf(PAYS_FOR_OTHER)).toBeLessThan(page.indexOf('Terms of Use'))
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
  })

  it('shows nothing and moves nothing at the start and on a return, until the person buys', async () => {
    const { app, core, store } = await startPhone({}, { purchases: [PAID] })
    refuseReport(core, 'otherIdentity')
    await returnToApp()
    expect(listReports(core).length).toBeGreaterThan(0)
    core.state.subscription = NO_SUBSCRIPTION
    const restarted = await startApp(core, store)
    await openSettings('subscription')
    await returnToApp()
    expect(findPlans(restarted)).toHaveLength(4)
    expectNoText()
    expect(core.countCalls('RestoreStorePurchase')).toBe(0)

    await subscribeToPlus()

    expect(restarted.text()).toContain(PAYS_FOR_OTHER)
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
    expect(app.exists()).toBe(false)
  })
})

describe('a phone without an identity', () => {
  it('has no plans, and the row that creates one opens the Account page', async () => {
    const { app } = await openSubscription({ identity: undefined })
    expect(findPlans(app)).toHaveLength(0)
    expectNoText()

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
    expect(core.countCalls('GetSubscription')).toBe(0)

    await report.answer()

    expect(core.countCalls('GetSubscription')).toBeGreaterThan(0)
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

    expect(app.text()).toContain('Plus monthly')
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

    for (const method of ['ReportStorePurchase', 'PrepareStorePurchase', 'GetSubscription', 'ListPlans']) {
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
