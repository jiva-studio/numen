/**
 * The subscription in the whole application: the last one read is kept on the phone for its identity, shown at once
 * and changed in place, and a subscription that is not known is not shown as none; one bought in Google Play is managed
 * there. The native half, the preferences of the phone, its opener of an address and the core behind `fetch` are stood in
 * for; a restart is a new application over the same preferences.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { COMPUTER_IDENTITY, COMPUTER_WORDS } from '@/shared/testing/identityCore'
import {
  closeSettings,
  listRowElements,
  openSettings,
  readLine,
  readPlan,
  tap,
  tapTestId,
} from '@/testing/settings/appScreen'
import { createSubscription } from '@/testing/settings/phone'
import {
  createPhoneCore,
  NO_NETWORK,
  PHONE_IDENTITY,
  STARTED_CORE,
  type PhoneCore,
  type PhoneCoreState,
} from '@/testing/settings/phoneCore'
import { createPlaySubscription } from '@/testing/settings/playSubscription'
import App from './App.vue'

const phone = vi.hoisted(() => ({
  preferences: new Map<string, string>(),
  native: {
    addListener: async () => ({ remove: async () => undefined }),
    getPurchases: async () => ({ purchases: [] }),
    getOffers: async () => ({ offers: [] }),
    setDarkMode: async () => undefined,
    start: async () => ({}),
  },
}))

vi.mock('@capacitor/core', async (importOriginal) => {
  const original = await importOriginal<typeof Capacitor>()
  return {
    ...original,
    Capacitor: { ...original.Capacitor, isNativePlatform: () => true },
    registerPlugin: () => phone.native,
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

const NO_SUBSCRIPTION = 'Your vaults on all your devices, with the Numen agent and dictation.'
const OFFLINE = { subscription: NO_NETWORK, plans: NO_NETWORK, usage: NO_NETWORK, remoteVaults: NO_NETWORK }
const OTHER_IDENTITY = { ...COMPUTER_IDENTITY, isBackedUp: true }

const mounted: VueWrapper[] = []

function closeApps(): void {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
}

async function startApp(core: PhoneCore): Promise<VueWrapper> {
  closeApps()
  vi.stubGlobal('fetch', core.fetch)
  const app = mount(App, { attachTo: document.body })
  mounted.push(app)
  await flushPromises()
  return app
}

async function startPhone(state: Partial<PhoneCoreState> = {}) {
  const core = createPhoneCore(state)
  return { core, app: await startApp(core) }
}

async function restartPhone(state: Partial<PhoneCoreState> = {}) {
  const { core } = await startPhone(state)
  await openSettings()
  return { core, app: await startApp(core) }
}

const STORE_ROW = /^(Update payment method|Renew .+|Manage in the store|Cancel subscription)$/
const ALL_SUBSCRIPTIONS = 'https://play.google.com/store/account/subscriptions'
const PLUS_IN_GOOGLE_PLAY = `${ALL_SUBSCRIPTIONS}?sku=plus&package=md.numen.notes`

const listStoreRows = (app: VueWrapper): string[] =>
  app
    .findAll('button')
    .map((button) => button.text())
    .filter((text) => STORE_ROW.test(text))

/** The addresses the page gave to the phone to open. */
const openedLinks: string[] = []

async function openSubscription(state: Partial<PhoneCoreState>) {
  const started = await startPhone(state)
  await openSettings('subscription')
  return started
}

const readSheet = (): string => document.querySelector('[role="dialog"]')?.textContent ?? ''

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

async function returnToApp(): Promise<void> {
  setVisibility('hidden')
  setVisibility('visible')
  await flushPromises()
}

async function wait(ms: number): Promise<void> {
  vi.advanceTimersByTime(ms)
  await flushPromises()
}

const has = (app: VueWrapper, testId: string): boolean => app.find(`[data-testid="${testId}"]`).exists()

beforeEach(() => {
  phone.native.start = async () => STARTED_CORE
  phone.preferences.clear()
  openedLinks.length = 0
  vi.stubGlobal('location', Object.assign(new URL(location.href), { assign: (url: string) => openedLinks.push(url) }))
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-23T12:00:00Z') })
})

afterEach(() => {
  closeApps()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('a subscription never read', () => {
  it('has a placeholder in place of the plan and the allowance until the answers arrive', async () => {
    const core = createPhoneCore()
    const usage = core.hold('GetUsage')
    const answers = core.hold('GetSubscription', 'ListPlans')
    const app = await startApp(core)

    await openSettings()
    expect(readLine(app, 'subscription')).toBe('')
    await tapTestId('settings-subscription')
    expect(has(app, 'subscription-placeholder')).toBe(true)
    expect(has(app, 'usage-placeholder')).toBe(true)
    expect(app.text()).not.toContain(NO_SUBSCRIPTION)

    await answers.answer()
    expect(has(app, 'subscription-placeholder')).toBe(false)
    expect(readPlan(app)).toBe('Plus')
    expect(has(app, 'usage-placeholder')).toBe(true)

    await usage.answer()
    expect(has(app, 'usage-placeholder')).toBe(false)
    expect(app.get('[data-testid="usage"]').text()).toContain('42%')
  })

  it('shows no subscription once the account server says so', async () => {
    const core = createPhoneCore({ subscription: createSubscription('none') })
    const answers = core.hold('GetSubscription')
    const app = await startApp(core)

    await openSettings('subscription')
    expect(app.text()).not.toContain(NO_SUBSCRIPTION)

    await answers.answer()
    expect(app.text()).toContain(NO_SUBSCRIPTION)
    expect(has(app, 'subscription-placeholder')).toBe(false)
    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('Choose a plan')
  })

  it('stays not known when the read fails, and the page says why', async () => {
    const { app } = await startPhone(OFFLINE)

    await openSettings('subscription')

    expect(app.text()).not.toContain(NO_SUBSCRIPTION)
    expect(has(app, 'subscription-placeholder')).toBe(true)
    expect(app.get('[role="alert"]').text()).toContain('no network')
    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('')
  })

  it('offers no plan to a subscriber whose plans cannot be read', async () => {
    const { app } = await startPhone({ plans: NO_NETWORK })

    await openSettings()

    expect(readLine(app, 'subscription')).not.toBe('Choose a plan')
  })

  it('has no placeholder on a phone without an identity', async () => {
    const { app } = await startPhone({ identity: undefined })

    await openSettings('subscription')

    expect(app.text()).toContain(NO_SUBSCRIPTION)
    expect(has(app, 'subscription-placeholder')).toBe(false)
    expect(has(app, 'usage-placeholder')).toBe(false)
  })
})

describe('the kept subscription', () => {
  it('refreshes a saved payment failure on restart before the vault list or settings open', async () => {
    const { core } = await startPhone({ subscription: createPlaySubscription('onHold') })
    const reads = core.countCalls('GetSubscription')
    core.state.subscription = createPlaySubscription('active')
    const refresh = core.hold('GetSubscription')

    const app = await startApp(core)

    expect(core.countCalls('GetSubscription')).toBe(reads + 1)
    expect(refresh.countWaiting()).toBe(1)
    await openSettings('subscription')
    expect(app.text()).toContain('Payment failed')

    await refresh.answer()
    expect(app.text()).not.toContain('Payment failed')
    expect(app.text()).toContain('Renews')
  })

  it.each([
    ['after a restart', (_app: VueWrapper, core: PhoneCore) => startApp(core)],
    [
      'on the next opening',
      async (app: VueWrapper) => {
        await closeSettings(app)
        return app
      },
    ],
  ])('is shown at once %s and changes in place', async (_when, comeBack) => {
    const { core, app: first } = await startPhone()
    await openSettings()
    const app = await comeBack(first, core)
    core.state.subscription = { ...createSubscription('active'), plan: 'max-year', usedBytes: 2 ** 30 }
    const answers = core.hold('GetSubscription', 'ListPlans')

    await openSettings()
    expect(readLine(app, 'subscription')).toBe('Plus')
    const rows = listRowElements(app)
    await tapTestId('settings-subscription')
    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12/03/2027')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(app.get('[data-testid="usage"]').text()).toContain('42%')
    await tap('Back')

    await answers.answer()
    expect(readLine(app, 'subscription')).toBe('Max')
    expect(listRowElements(app)).toHaveLength(rows.length)
    await tapTestId('settings-subscription')
    expect(app.text()).toContain('1 GB of 20 GB')
  })

  it('stays with the allowance on a phone without a network, also after one more restart', async () => {
    const { core } = await restartPhone()
    Object.assign(core.state, OFFLINE)

    for (let start = 0; start < 2; start++) {
      const app = await startApp(core)
      await openSettings('subscription')
      expect(readPlan(app)).toBe('Plus')
      expect(app.text()).toContain('12/03/2027')
      expect(app.get('[data-testid="usage"]').text()).toContain('42%')
    }
  })

  it('keeps the names of the plans when only the subscription is read again', async () => {
    const { core, app } = await restartPhone()
    core.state.plans = NO_NETWORK
    core.state.subscription = { ...createSubscription('active'), usedBytes: 2 ** 30 }

    await openSettings('subscription')

    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('1 GB of 20 GB')
  })

  it('shows no subscription at once when the last answer has none', async () => {
    const { core, app } = await restartPhone({ subscription: createSubscription('none') })
    core.hold('GetSubscription', 'ListPlans')

    await openSettings()
    expect(readLine(app, 'subscription')).toBe('Choose a plan')
    await tapTestId('settings-subscription')

    expect(app.text()).toContain(NO_SUBSCRIPTION)
    expect(has(app, 'subscription-placeholder')).toBe(false)
  })

  it('stacks its failed payment on the first page at once', async () => {
    const { core, app } = await restartPhone({ subscription: createSubscription('grace') })
    core.hold('GetSubscription', 'ListPlans')

    await openSettings()

    expect(app.get('[data-testid="settings-screen"]').text()).toContain('04/01/2027')
  })

  it('offers the deletion of the cloud data on the Account page at once', async () => {
    const { core, app } = await restartPhone()
    core.hold('GetSubscription', 'ListPlans')

    await openSettings('account')

    expect(has(app, 'delete-cloud-data')).toBe(true)
  })

  it('is read once by an opening of the settings, and not again by its page', async () => {
    const { core } = await startPhone()
    await tap(/, switch vault$/)
    const count = core.countCalls('test.account.service/GetSubscription')

    await tapTestId('open-settings')
    await tapTestId('settings-subscription')

    expect(core.countCalls('test.account.service/GetSubscription')).toBe(count + 1)
    expect(core.countCalls('test.account.service/ListPlans')).toBe(1)
  })

  it.each(['store', 'googlePlay'])('is dropped when an older version stored it without %s', async (field) => {
    const { core } = await startPhone({ subscription: createPlaySubscription('active') })
    await openSettings()
    const kept = [...phone.preferences].filter(([, value]) => value.includes('plus-year'))
    expect(kept).not.toHaveLength(0)
    for (const [key, value] of kept) {
      const older: unknown = JSON.parse(value, (name, part: unknown) => (name === field ? undefined : part))
      phone.preferences.set(key, JSON.stringify(older))
    }
    const answers = core.hold('GetSubscription', 'ListPlans')
    const app = await startApp(core)

    await openSettings('subscription')
    expect(has(app, 'subscription-placeholder')).toBe(true)

    await answers.answer()
    expect(readPlan(app)).toBe('Plus')
  })

  it.each(['', 'half', 'null', '42', '[]', '{}', `{"accountFingerprint":"${PHONE_IDENTITY.accountFingerprint}"}`])(
    'is ignored when the storage holds %o in its place',
    async (unreadable) => {
      const { core } = await startPhone()
      await openSettings()
      const kept = [...phone.preferences].filter(([, value]) => value.includes('plus-year'))
      expect(kept).not.toHaveLength(0)
      for (const [key] of kept) phone.preferences.set(key, unreadable)
      const answers = core.hold('GetSubscription', 'ListPlans')
      const app = await startApp(core)

      await openSettings('subscription')
      expect(has(app, 'subscription-placeholder')).toBe(true)

      await answers.answer()
      expect(readPlan(app)).toBe('Plus')
    },
  )
})

describe('the kept subscription and another identity', () => {
  it('is removed after a restart with another identity', async () => {
    const { core } = await startPhone()
    await openSettings()
    core.state.identity = OTHER_IDENTITY
    core.hold('GetSubscription', 'ListPlans')
    const other = await startApp(core)

    await openSettings('subscription')
    expect(other.text()).not.toContain('Plus')
    expect(has(other, 'subscription-placeholder')).toBe(true)

    core.state.identity = PHONE_IDENTITY
    const back = await startApp(core)
    await openSettings()
    expect(readLine(back, 'subscription')).toBe('')
  })

  it('is removed once the identity is deleted from the phone', async () => {
    const { core, app } = await startPhone()
    await openSettings('account')
    await tap(/^Delete identity/)
    await tap('Delete')
    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('Choose a plan')

    core.state.identity = PHONE_IDENTITY
    core.hold('GetSubscription', 'ListPlans')
    const restarted = await startApp(core)
    await openSettings()
    expect(readLine(restarted, 'subscription')).toBe('')
  })

  it('is not shown once the phone restored another identity', async () => {
    const { core, app } = await startPhone({ identity: { ...PHONE_IDENTITY, isBackedUp: false } })
    await openSettings('account')
    const answers = core.hold('GetSubscription', 'ListPlans')

    await tap(/^Restore from words/)
    await tap('Replace')
    await app.get('textarea').setValue(COMPUTER_WORDS.join(' '))
    await tap('Restore')
    await closeSettings(app)
    await openSettings()

    expect(readLine(app, 'account')).toBe('Identity 5B8E … 5555')
    expect(readLine(app, 'subscription')).toBe('')
    await answers.answer()
    expect(readLine(app, 'subscription')).toBe('Plus')
  })

  it('is not taken from an answer that arrives after the identity was deleted', async () => {
    const { core, app } = await startPhone()
    const answers = core.hold('GetSubscription', 'ListPlans')
    await openSettings('account')
    await tap(/^Delete identity/)
    await tap('Delete')

    await answers.answer()

    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('Choose a plan')
    core.state.identity = PHONE_IDENTITY
    core.hold('GetSubscription', 'ListPlans')
    const restarted = await startApp(core)
    await openSettings()
    expect(readLine(restarted, 'subscription')).toBe('')
  })
})

describe('a subscription bought in Google Play', () => {
  it.each([
    ['active', ['Manage in the store', 'Cancel subscription']],
    ['cancelled', ['Renew Plus', 'Manage in the store']],
    ['paymentFailed', ['Update payment method', 'Manage in the store', 'Cancel subscription']],
    ['onHold', ['Update payment method', 'Manage in the store', 'Cancel subscription']],
  ] as const)('that is %s has the rows of the store, which open its page there', async (state, rows) => {
    const { app } = await openSubscription({ subscription: createPlaySubscription(state) })
    expect(listStoreRows(app)).toEqual(rows)

    const opening = rows.filter((row) => row !== 'Cancel subscription')
    for (const row of opening) await tap(row)

    expect(openedLinks).toEqual(opening.map(() => PLUS_IN_GOOGLE_PLAY))
  })

  it('opens the page of all subscriptions while its product is not known', async () => {
    await openSubscription({ subscription: createPlaySubscription('active'), plans: NO_NETWORK })

    await tap('Manage in the store')

    expect(openedLinks).toEqual([ALL_SUBSCRIPTIONS])
  })

  it('is cancelled in Google Play, which only the confirmed sheet opens', async () => {
    await openSubscription({ subscription: createPlaySubscription('active') })

    await tap('Cancel subscription')
    expect(readSheet()).toContain('Your vaults keep syncing until 12/03/2027.')
    await tap('Keep subscription')
    expect(openedLinks).toEqual([])

    await tap('Cancel subscription')
    await tap('Cancel subscription')
    expect(openedLinks).toEqual([PLUS_IN_GOOGLE_PLAY])
  })

  it('shows its plan and storage without a date while it is on hold, and why', async () => {
    const { app } = await openSubscription({ subscription: createPlaySubscription('onHold') })

    expect(app.text()).toContain('Current plan')
    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(app.text()).not.toContain('Renews')
    expect(app.text()).not.toContain('12/04/2027')
    expect(app.text()).toContain('Payment failed')
    expect(app.text()).toContain(
      'The payment did not go through. Your vaults in the cloud can only be read. Update the payment method to sync again.',
    )
  })

  it('shows its plan and storage without a date to renew after a failed payment', async () => {
    const { app } = await openSubscription({ subscription: createPlaySubscription('paymentFailed') })

    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(app.text()).not.toContain('Renews')
  })

  it('has no date in the cancel sheet while it is on hold', async () => {
    await openSubscription({ subscription: createPlaySubscription('onHold') })

    await tap('Cancel subscription')

    expect(readSheet()).toContain('Cancel the subscription?')
    expect(readSheet()).toContain('The vaults in the cloud can only be read. Nothing on your devices is deleted.')
    expect(readSheet()).not.toMatch(/until|2027/)
  })
})

describe('a subscription with no row of a store', () => {
  it.each([
    ['bought on the website', { ...createSubscription('active'), store: 'website' }],
    ['of the website whose payment failed', { ...createPlaySubscription('onHold'), store: 'website' }],
    ['bought in the App Store', { ...createSubscription('active'), store: 'appStore' }],
    ['of a store the phone does not know', { ...createSubscription('active'), store: 'other' }],
    ['of a server that sends no store', createSubscription('active')],
    ['that another person pays', { ...createPlaySubscription('active'), role: 'member' }],
  ])('is one %s, and its plan is shown', async (_kind, subscription) => {
    const { app } = await openSubscription({ subscription })

    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(listStoreRows(app)).toEqual([])
  })
})

describe('a return to the app from Google Play', () => {
  const READ = 'test.account.service/GetSubscription'

  /** Opens the Subscription page and counts the reads of the subscription after that. */
  async function openPage() {
    const { core, app } = await openSubscription({ subscription: createPlaySubscription('active') })
    const count = core.countCalls(READ)
    return { core, app, countReads: () => core.countCalls(READ) - count }
  }

  beforeEach(() => {
    vi.useFakeTimers({
      toFake: ['Date', 'setTimeout', 'clearTimeout'],
      now: new Date('2026-12-23T12:00:00Z'),
    })
  })

  afterEach(() => setVisibility('visible'))

  it('rechecks a failed payment until it clears on the open subscription page', async () => {
    const { core, app } = await openSubscription({ subscription: createPlaySubscription('onHold') })
    const reads = core.countCalls(READ)
    core.state.subscription = NO_NETWORK
    await wait(60_000)
    expect(app.text()).toContain('Payment failed')

    core.state.subscription = createPlaySubscription('active')
    await wait(60_000)
    expect(app.text()).not.toContain('Payment failed')
    await wait(60_000)
    expect(core.countCalls(READ)).toBe(reads + 2)
  })

  it('pauses payment checks while the app is hidden or the vault list is closed', async () => {
    const { core } = await startPhone({ subscription: createPlaySubscription('paymentFailed') })
    await tap(/, switch vault$/)
    const reads = core.countCalls(READ)
    setVisibility('hidden')
    await wait(60_000)
    expect(core.countCalls(READ)).toBe(reads)

    setVisibility('visible')
    await wait(60_000)
    expect(core.countCalls(READ)).toBe(reads + 1)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(readSheet()).toBe('')
    await wait(60_000)
    expect(core.countCalls(READ)).toBe(reads + 1)
  })

  it('reads the subscription again while the settings are open', async () => {
    const { core, app, countReads } = await openPage()
    core.state.subscription = createPlaySubscription('cancelled')

    await returnToApp()

    expect(countReads()).toBe(1)
    expect(listStoreRows(app)).toEqual(['Renew Plus', 'Manage in the store'])
  })

  it('reads it once more 10 seconds later, for a change that reached the server late', async () => {
    const { core, app, countReads } = await openPage()
    await returnToApp()
    core.state.subscription = createPlaySubscription('cancelled')

    await wait(9_999)
    expect(countReads()).toBe(1)
    await wait(1)
    expect(countReads()).toBe(2)
    expect(listStoreRows(app)).toEqual(['Renew Plus', 'Manage in the store'])

    await wait(60_000)
    expect(countReads()).toBe(2)
  })

  it('reads it once more only after the last return', async () => {
    const { countReads } = await openPage()
    await returnToApp()
    await wait(5_000)
    await returnToApp()
    expect(countReads()).toBe(2)

    await wait(9_999)
    expect(countReads()).toBe(2)
    await wait(1)
    expect(countReads()).toBe(3)
  })

  it('reads nothing more once the settings are closed', async () => {
    const { app, countReads } = await openPage()
    await returnToApp()
    expect(countReads()).toBe(1)

    await closeSettings(app)
    await wait(10_000)
    await returnToApp()
    await wait(10_000)

    expect(countReads()).toBe(1)
  })
})
