/**
 * Buying the subscription in Google Play in the whole application: the paths from a tap to the page. The rules of a
 * purchase are tested in `features/store-purchase`. The native half, Google Play (`playStore.ts`), the preferences of the
 * phone and the core behind `fetch` are stood in for; a restart is a new application over the same preferences.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { returnToApp, setVisibility } from '@/shared/testing/screen'
import { openSettings, readPlan, tap, tapTestId } from '@/testing/settings/appScreen'
import { createSubscription } from '@/testing/settings/phone'
import {
  createPhoneCore,
  PHONE_IDENTITY,
  STARTED_CORE,
  type PhoneCore,
  type PhoneCoreState,
} from '@/testing/settings/phoneCore'
import {
  createPlayStore,
  type PlayStore,
  type PlayStoreSetup,
} from '@/testing/settings/playStore'
import {
  acceptPurchases,
  answerRestores,
  createReport,
  failReports,
  listReports,
  listRestores,
  MAX_ON_WEBSITE,
  NO_SUBSCRIPTION,
  PAID,
  PAID_BEFORE,
  PLUS_IN_PLAY,
} from '@/testing/settings/purchasePhone'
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

const PLUS_ON_HOLD = { ...createSubscription('readOnly'), plan: 'plus-month', role: 'owner', store: 'googlePlay', isPaymentFailed: true }
const MOVE_DETAIL = 'Move the subscription of this Google account to this identity'
const NO_CONNECTION = "Can't reach Google Play"
const NOT_CONFIRMED = 'Paid, waiting for confirmation'
const NOT_FOUND = 'No subscription found'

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

async function startPhone(state: Partial<PhoneCoreState> = {}, play: PlayStoreSetup = {}) {
  const store = createPlayStore(play)
  const core = createPhoneCore({ subscription: NO_SUBSCRIPTION, ...state })
  acceptPurchases(core, store)
  return { core, store, app: await startApp(core, store) }
}

async function openSubscription(state: Partial<PhoneCoreState> = {}, play: PlayStoreSetup = {}) {
  const started = await startPhone(state, play)
  await openSettings('subscription')
  return started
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
  it('replace their placeholder with the names of the server and the prices of Google, by the month and by the year', async () => {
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

  it('give way to the reason of Google Play, without the row that restores, until a return to the app loads them', async () => {
    const { app, store } = await openSubscription({}, { failure: 'noConnection' })
    expect(app.text()).toContain(NO_CONNECTION)
    expect(findPlans(app)).toHaveLength(0)
    expect(has(app, 'restore-purchases')).toBe(false)
    store.state.failure = undefined

    await showAppAgain()

    expect(app.text()).not.toContain(NO_CONNECTION)
    expect(findPlans(app)).toHaveLength(4)
    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it('leave the row that restores in place when Google Play sells none of them', async () => {
    const { app } = await openSubscription({}, { offers: [] })

    expect(app.text()).toContain('No plans in Google Play')
    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it.each([
    ['bought on the website', MAX_ON_WEBSITE],
    ['on hold', PLUS_ON_HOLD],
  ])('are not shown, nor the row that restores, with a subscription %s', async (_kind, subscription) => {
    const { app } = await openSubscription({ subscription }, { purchases: [PAID_BEFORE] })

    expect(app.text()).toContain('Current plan')
    expect(findPlans(app)).toHaveLength(0)
    expect(has(app, 'restore-purchases')).toBe(false)
    expect(app.text()).not.toMatch(/website|numen\.md/i)
  })

  it('are not shown on a phone without an identity, whose row shows the words of a new one at once', async () => {
    const { app } = await openSubscription({ identity: undefined })
    expect(findPlans(app)).toHaveLength(0)

    await tap(/^Create identity/)

    expect(has(app, 'recovery-words')).toBe(true)
    await tap('Back')
    expect(has(app, 'restore-purchases')).toBe(true)
  })

  it('are not shown on a phone without an identity, and Restore purchases opens the Account page', async () => {
    const { app, core } = await openSubscription({ identity: undefined }, { purchases: [PAID_BEFORE] })
    expect(findPlans(app)).toHaveLength(0)

    await tap(/^Restore purchases/)

    expect(has(app, 'restore-from-words')).toBe(true)
    expect(listRestores(core)).toEqual([])
  })
})

describe('a purchase', () => {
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

  it('without an answer of the server is shown in place of the plans, also after a restart, until it is confirmed', async () => {
    const { core, store } = await openSubscription()
    failReports(core)
    await subscribeToPlus()

    const app = await startApp(core, store)
    await openSettings('subscription')
    expect(app.text()).toContain(NOT_CONFIRMED)
    expect(findPlans(app)).toHaveLength(0)
    acceptPurchases(core, store)
    await showAppAgain()

    expect(app.text()).toContain('You now have the Plus plan')
    await tap('Done')
    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).not.toContain(NOT_CONFIRMED)
  })
})

describe('a purchase confirmed later', () => {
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
        return { subscription: PLUS_IN_PLAY }
      },
    }

    await subscribeToPlus()

    expect(listReports(core)).toHaveLength(1)
    expect(has(app, 'subscription-thanks')).toBe(false)
  })
})

describe('a restore', () => {
  it('moves the subscription of another identity, which is offered in place of the plans', async () => {
    const { app, core } = await openSubscription({}, { purchases: [PAID_BEFORE] })
    answerRestores(core, { 'invented-paid': PLUS_IN_PLAY })
    expect(readRestoreRow(app)).toBe(`Restore purchases${MOVE_DETAIL}`)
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
    await tap('OK')

    expect(readSheet()).toBe('')
    expect(app.text()).not.toContain(NOT_FOUND)
    expect(findPlans(app)).toHaveLength(4)
  })

  it('is dropped when the identity is deleted', async () => {
    const purchases = [{ ...PAID_BEFORE, purchasedAt: 2 }, { ...PAID_BEFORE, purchaseToken: 'invented-second', purchasedAt: 1 }]
    const { core } = await openSubscription({}, { purchases })
    answerRestores(core, { 'invented-paid': 'ended', 'invented-second': PLUS_IN_PLAY })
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
