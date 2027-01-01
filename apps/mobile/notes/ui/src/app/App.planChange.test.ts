/**
 * The change of the plan of a running subscription in the whole application, in Google Play and in the App Store. The
 * native half, the stores (`playStore.ts`, `appStore.ts`) and the core behind `fetch` are stood in for.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { openSettings, readPlan, tap } from '@/testing/settings/appScreen'
import { createAppStore, getPurchaseId } from '@/testing/settings/appStore'
import type { MemoryPurchase } from '@/testing/settings/memoryStore'
import { createPhoneCore, NO_NETWORK, STARTED_CORE } from '@/testing/settings/phoneCore'
import { createPlayStore } from '@/testing/settings/playStore'
import {
  acceptPurchases,
  failReports,
  listReports,
  PAID_BEFORE,
  PURCHASER,
} from '@/testing/settings/purchasePhone'
import { createAppStoreSubscription, createPlaySubscription } from '@/testing/settings/playSubscription'
import App from './App.vue'

const phone = vi.hoisted(() => ({
  platform: 'android',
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
  Preferences: { get: async () => ({ value: null }), set: async () => undefined },
}))

type State = 'active' | 'cancelled'

const mounted: VueWrapper[] = []

async function openPlans(core: ReturnType<typeof createPhoneCore>): Promise<VueWrapper> {
  vi.stubGlobal('fetch', core.fetch)
  const app = mount(App, { attachTo: document.body })
  mounted.push(app)
  await flushPromises()
  await openSettings('subscription')
  await tap('Change plan')
  return app
}

/** The plans of a phone with Plus by the month, bought in Google Play. */
async function openInPlay(
  state: State = 'active',
  purchases: readonly MemoryPurchase[] = [PAID_BEFORE],
  bought = 'max-month',
) {
  const store = createPlayStore({ purchases })
  const core = createPhoneCore({
    subscription: { ...createPlaySubscription(state), plan: 'plus-month' },
  })
  acceptPurchases(core, store, { ...createPlaySubscription('active'), plan: bought })
  Object.assign(phone.stores.PlayBilling, store.plugin)
  return { core, store, app: await openPlans(core) }
}

/** The plans of an iPhone with Plus by the month, bought in the App Store. */
async function openInAppStore(state: State = 'active', bought = 'plus-month') {
  phone.platform = 'ios'
  const store = createAppStore({
    purchases: [{ ...PAID_BEFORE, productId: 'numen_plus_monthly' }],
  })
  const running = { ...createAppStoreSubscription(state), plan: 'plus-month' }
  const core = createPhoneCore({ subscription: running })
  acceptPurchases(core, store, { ...running, plan: bought })
  Object.assign(phone.stores.AppStore, store.plugin)
  return { core, store, app: await openPlans(core) }
}

const readSheet = (): string => document.querySelector('[role="dialog"]')?.textContent ?? ''

const findPlan = (app: VueWrapper, name: string) => {
  const found = app.findAll('[data-testid="plan"]').find((row) => row.text().startsWith(name))
  if (!found) throw new Error(`no plan ${name}`)
  return found
}

const hasThanks = (app: VueWrapper): boolean =>
  app.find('[data-testid="subscription-thanks"]').exists()

async function switchTo(name: string): Promise<void> {
  await tap(new RegExp(`^${name}`))
  await tap(`Switch to ${name}`)
}

beforeEach(() => {
  phone.platform = 'android'
  phone.native.start = async () => STARTED_CORE
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-23T12:00:00Z') })
})

afterEach(() => {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('a change of the plan in Google Play', () => {
  it.each(['active', 'cancelled'] as const)(
    'replaces the purchase of a subscription that is %s, and the new plan is shown',
    async (state) => {
      const { app, core, store } = await openInPlay(state)
      expect(findPlan(app, 'Plus').text()).toContain('Current plan')

      await tap(/^Max/)
      expect(readSheet()).toContain('Switch to Max?')
      expect(readSheet()).toContain('The new plan starts at once. 30,00 € / month')
      expect(store.requests).toEqual([])
      await tap('Switch to Max')

      expect(core.getRequests('PrepareStorePurchase')).toEqual([
        { plan: 'max-month', store: 'googlePlay' },
      ])
      expect(store.requests).toEqual([
        {
          productId: 'max',
          basePlanId: 'monthly',
          purchaserId: PURCHASER,
          oldPurchaseToken: PAID_BEFORE.purchaseToken,
          oldProductId: 'plus',
          replacementMode: 'chargeProratedPrice',
        },
      ])
      expect(store.state.purchases.map((one) => one.productId)).toEqual(['max'])
      expect(app.text()).toContain('You now have the Max plan')
      await tap('Done')
      expect(readPlan(app)).toBe('Max')
      await tap('Back')
      expect(app.find('[data-testid="settings-subscription"]').exists()).toBe(true)
    },
  )

  it('to the other period of the same plan has the date of the new price', async () => {
    const { app, store } = await openInPlay('active', [PAID_BEFORE], 'plus-year')
    await app.get('[role="radio"][value="yearly"]').trigger('click')

    await tap(/^Plus/)
    expect(readSheet()).toContain('You pay the new price from 12/03/2027. 117,60 € / year')
    await tap('Switch to Plus')

    expect(store.state.purchases).toHaveLength(1)
    expect(app.text()).toContain('You now have the Plus plan')
  })

  it.each([
    ['nothing', []],
    ['another subscription', [{ ...PAID_BEFORE, productId: 'light' }]],
  ])('opens no dialog when the Google account pays for %s', async (_kind, purchases) => {
    const { app, core, store } = await openInPlay('active', purchases)

    await switchTo('Max')

    expect(app.text()).toContain('No subscription found')
    expect(core.countCalls('PrepareStorePurchase')).toBe(0)
    expect(store.requests).toEqual([])
  })

  it('has the reason when the account server does not prepare it, and Google does not open', async () => {
    const { app, core, store } = await openInPlay()
    core.state.storePurchase = { ...core.state.storePurchase, prepare: () => NO_NETWORK }

    await switchTo('Max')

    expect(app.text()).toContain(NO_NETWORK.message)
    expect(store.requests).toEqual([])
  })

  it('opens no dialog when the plan was changed elsewhere since it was shown', async () => {
    const { app, core, store } = await openInPlay()
    core.state.subscription = { ...createPlaySubscription('active'), plan: 'light-month' }
    store.state.purchases = [{ ...PAID_BEFORE, productId: 'light' }]

    await switchTo('Max')

    expect(store.requests).toEqual([])
    expect(findPlan(app, 'Light').text()).toContain('Current plan')
  })

  it('closed in the dialog leaves the plan and the plans as they were', async () => {
    const { app, core, store } = await openInPlay()
    store.state.dialogEnd = 'closes'

    await switchTo('Max')

    expect(listReports(core)).toEqual([])
    expect(findPlan(app, 'Plus').text()).toContain('Current plan')
    expect(app.findAll('[data-testid="plan"]')).toHaveLength(4)
  })
})

describe('a change of the plan in the App Store', () => {
  it('to a higher plan starts at once', async () => {
    const { app, store } = await openInAppStore('active', 'max-month')

    await tap(/^Max/)
    expect(readSheet()).toContain('The new plan starts at once.')
    await tap('Switch to Max')

    expect(store.requests).toEqual([{ productId: 'numen_max_monthly', purchaserId: PURCHASER }])
    expect(store.finished).toEqual([getPurchaseId(PAID_BEFORE.purchaseToken)])
    expect(app.text()).toContain('You now have the Max plan')
  })

  it.each(['active', 'cancelled'] as const)(
    'to a lower plan of a subscription that is %s keeps the current one and names the day the new one starts',
    async (state) => {
      const { app, core, store } = await openInAppStore(state)

      await tap(/^Light/)
      expect(readSheet()).toContain('The new plan starts on 12/03/2027. 6,00 € / month')
      await tap('Switch to Light')

      expect(listReports(core)).toHaveLength(1)
      expect(store.finished).toEqual([getPurchaseId(PAID_BEFORE.purchaseToken)])
      expect(hasThanks(app)).toBe(false)
      expect(findPlan(app, 'Plus').text()).toContain('Current plan')
      expect(findPlan(app, 'Light').text()).toContain('Starts on 12/03/2027')
      await tap('Back')
      expect(readPlan(app)).toBe('Plus')
    },
  )

  it('to a lower plan is shown also when the account server does not answer the report', async () => {
    const { app, core } = await openInAppStore()
    failReports(core)

    await switchTo('Light')

    expect(findPlan(app, 'Light').text()).toContain('Starts on 12/03/2027')
    expect(app.text()).not.toContain('Paid, waiting for confirmation')
  })
})
