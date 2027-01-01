/**
 * The subscription in the whole application: the last one read is kept on the phone for its identity, shown at once
 * and changed in place, and a subscription that is not known is not shown as none; one bought in the store of the phone is
 * managed there. The native half, with the stores, the preferences of the phone, its opener of an address and the core behind `fetch` are stood in
 * for; a restart is a new application over the same preferences.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import type * as Ui from '@numen/ui'
import { COMPUTER_WORDS } from '@/shared/testing/identityWire'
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
import { createAppStoreSubscription, createPlaySubscription } from '@/testing/settings/playSubscription'
import App from './App.vue'

/** The addresses the page gave to the phone to open. */
const openedLinks = vi.hoisted((): string[] => [])

vi.mock('@numen/ui', async (importOriginal) => {
  const ui = await importOriginal<typeof Ui>()
  const win = {
    addEventListener: ui.win.addEventListener.bind(ui.win),
    removeEventListener: ui.win.removeEventListener.bind(ui.win),
    navigator: ui.win.navigator,
    location: { assign: (url: string) => openedLinks.push(url) },
  }
  return { ...ui, win }
})

/** The calls of the page to the App Store: what it opens there, with the address given for a phone without the sheet. */
const openedInAppStore = vi.hoisted((): string[] => [])
/** What the App Store waits for before it says that its sheet was closed. */
const sheet = vi.hoisted(() => ({ closing: Promise.resolve() }))

const phone = vi.hoisted(() => ({
  platform: 'android',
  preferences: new Map<string, string>(),
  native: {
    addListener: async () => ({ remove: async () => undefined }),
    getPurchases: async () => ({ purchases: [] }),
    getOffers: async () => ({ offers: [] }),
    setDarkMode: async () => undefined,
    start: async () => ({}),
  },
  appStore: {
    addListener: async () => ({ remove: async () => undefined }),
    getPurchases: async () => ({ purchases: [] }),
    getOffers: async () => ({ offers: [] }),
    openManagement: async ({ subscriptionsUrl }: { subscriptionsUrl: string }) => {
      openedInAppStore.push(`subscriptions ${subscriptionsUrl}`)
      await sheet.closing
    },
    openPaymentMethod: async () => {
      openedInAppStore.push('payment method')
    },
  },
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
    registerPlugin: (name: string) => (name === 'AppStore' ? phone.appStore : phone.native),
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
const OFFLINE = {
  subscription: NO_NETWORK,
  plans: NO_NETWORK,
  usage: NO_NETWORK,
  remoteVaults: NO_NETWORK,
}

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

const STORE_ROW = /^(Update payment method|Renew .+|Change plan|Manage in the store|Cancel subscription)$/
const ALL_SUBSCRIPTIONS = 'https://play.google.com/store/account/subscriptions'
const APPLE_SUBSCRIPTIONS = 'https://apps.apple.com/account/subscriptions'
const PLUS_IN_GOOGLE_PLAY = `${ALL_SUBSCRIPTIONS}?sku=plus&package=md.numen.notes`

const listStoreRows = (app: VueWrapper): string[] =>
  app
    .findAll('button')
    .map((button) => button.text())
    .filter((text) => STORE_ROW.test(text))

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

function startAsIPhone(): void {
  phone.platform = 'ios'
  phone.native.start = async () => ({ ...STARTED_CORE, subscriptionsUrl: APPLE_SUBSCRIPTIONS })
}

const has = (app: VueWrapper, testId: string): boolean =>
  app.find(`[data-testid="${testId}"]`).exists()

beforeEach(() => {
  phone.platform = 'android'
  phone.native.start = async () => STARTED_CORE
  phone.preferences.clear()
  openedLinks.length = 0
  openedInAppStore.length = 0
  sheet.closing = Promise.resolve()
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
    expect(has(app, 'restore-purchases')).toBe(false)

    await answers.answer()
    expect(app.text()).toContain(NO_SUBSCRIPTION)
    expect(has(app, 'restore-purchases')).toBe(true)
    expect(has(app, 'subscription-placeholder')).toBe(false)
    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('No plan')
  })

  it('stays not known when the read fails, and the page says why', async () => {
    const { app } = await startPhone(OFFLINE)

    await openSettings('subscription')

    expect(app.text()).not.toContain(NO_SUBSCRIPTION)
    expect(has(app, 'subscription-placeholder')).toBe(true)
    expect(document.querySelector('[role="alert"]')?.textContent).toContain('No network')
    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('')
  })

  it('offers no plan to a subscriber whose plans cannot be read', async () => {
    const { app } = await startPhone({ plans: NO_NETWORK })

    await openSettings()

    expect(readLine(app, 'subscription')).not.toBe('No plan')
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
    core.state.subscription = {
      ...createSubscription('active'),
      plan: 'max-year',
      usedBytes: 2 ** 30,
    }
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

  it('shows no subscription at once when the last answer has none', async () => {
    const { core, app } = await restartPhone({ subscription: createSubscription('none') })
    core.hold('GetSubscription', 'ListPlans')

    await openSettings()
    expect(readLine(app, 'subscription')).toBe('No plan')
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
})

describe('the kept subscription and another identity', () => {
  it('is removed once the identity is deleted from the phone', async () => {
    const { core, app } = await startPhone()
    await openSettings('account')
    await tap(/^Delete identity/)
    await tap('Delete')
    await tap('Back')
    expect(readLine(app, 'subscription')).toBe('No plan')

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

    expect(readLine(app, 'account')).toBe('5B8E … 5555')
    expect(readLine(app, 'subscription')).toBe('')
    await answers.answer()
    expect(readLine(app, 'subscription')).toBe('Plus')
  })
})

describe('a subscription bought in Google Play', () => {
  it.each([
    ['active', ['Change plan', 'Manage in the store', 'Cancel subscription']],
    ['cancelled', ['Renew Plus', 'Change plan', 'Manage in the store']],
    ['paymentFailed', ['Update payment method', 'Manage in the store', 'Cancel subscription']],
    ['onHold', ['Update payment method', 'Manage in the store', 'Cancel subscription']],
  ] as const)(
    'that is %s has the rows of the store, which open its page there',
    async (state, rows) => {
      const { app } = await openSubscription({ subscription: createPlaySubscription(state) })
      expect(listStoreRows(app)).toEqual(rows)

      const opening = rows.filter((row) => row !== 'Cancel subscription' && row !== 'Change plan')
      for (const row of opening) await tap(row)

      expect(openedLinks).toEqual(opening.map(() => PLUS_IN_GOOGLE_PLAY))
    },
  )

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
    const { app } = await openSubscription({
      subscription: createPlaySubscription('paymentFailed'),
    })

    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(app.text()).not.toContain('Renews')
  })

  it('has no date in the cancel sheet while it is on hold', async () => {
    await openSubscription({ subscription: createPlaySubscription('onHold') })

    await tap('Cancel subscription')

    expect(readSheet()).toContain('Cancel the subscription?')
    expect(readSheet()).toContain(
      'The vaults in the cloud can only be read. Nothing on your devices is deleted.',
    )
    expect(readSheet()).not.toMatch(/until|2027/)
  })
})

describe('a subscription that is not managed on this phone', () => {
  it.each([
    ['bought on the website', { ...createSubscription('active'), store: 'website' }],
    [
      'of the website whose payment failed',
      { ...createPlaySubscription('onHold'), store: 'website' },
    ],
    ['bought in the App Store', createAppStoreSubscription('active')],
    ['of a store the phone does not know', { ...createSubscription('active'), store: 'other' }],
    ['of a server that sends no store', createSubscription('active')],
  ])('and is one %s says where to cancel it', async (_kind, subscription) => {
    const { app } = await openSubscription({ subscription })
    expect(listStoreRows(app)).toEqual(['Cancel subscription'])

    await tap('Cancel subscription')

    expect(readSheet()).toContain('Cancel it where you bought it.')
    expect(openedLinks).toEqual([])
  })

  it.each([
    ['that another person pays', { ...createPlaySubscription('active'), role: 'member' }],
    ['cancelled in the App Store', createAppStoreSubscription('cancelled')],
  ])('and is one %s has no row, and its plan is shown', async (_kind, subscription) => {
    const { app } = await openSubscription({ subscription })

    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(listStoreRows(app)).toEqual([])
  })
})

describe('a subscription bought in the App Store on an iPhone', () => {
  const MANAGEMENT = `subscriptions ${APPLE_SUBSCRIPTIONS}`

  beforeEach(startAsIPhone)

  it.each([
    ['active', ['Change plan', 'Manage in the store', 'Cancel subscription'], [MANAGEMENT]],
    ['cancelled', ['Renew Plus', 'Change plan', 'Manage in the store'], [MANAGEMENT, MANAGEMENT]],
    [
      'paymentFailed',
      ['Update payment method', 'Manage in the store', 'Cancel subscription'],
      ['payment method', MANAGEMENT],
    ],
    [
      'onHold',
      ['Update payment method', 'Manage in the store', 'Cancel subscription'],
      ['payment method', MANAGEMENT],
    ],
  ] as const)(
    'that is %s has the rows of the store, which open its pages there',
    async (state, rows, opened) => {
      const { app } = await openSubscription({ subscription: createAppStoreSubscription(state) })
      expect(listStoreRows(app)).toEqual(rows)

      const opening = rows.filter((row) => row !== 'Cancel subscription' && row !== 'Change plan')
      for (const row of opening) await tap(row)

      expect(openedInAppStore).toEqual(opened)
      expect(openedLinks).toEqual([])
    },
  )

  it('is cancelled in the App Store, which only the confirmed sheet opens', async () => {
    await openSubscription({ subscription: createAppStoreSubscription('active') })

    await tap('Cancel subscription')
    expect(openedInAppStore).toEqual([])
    await tap('Cancel subscription')

    expect(openedInAppStore).toEqual([MANAGEMENT])
  })

  it('is read when the sheet of the App Store closes, and once more 10 seconds later', async () => {
    vi.useFakeTimers({
      toFake: ['Date', 'setTimeout', 'clearTimeout'],
      now: new Date('2026-12-23T12:00:00Z'),
    })
    const { core, app } = await openSubscription({
      subscription: createAppStoreSubscription('active'),
    })
    const count = core.countCalls('test.account.service/GetSubscription')
    const countReads = (): number =>
      core.countCalls('test.account.service/GetSubscription') - count
    let closeSheet = (): void => undefined
    sheet.closing = new Promise((resolve) => {
      closeSheet = resolve
    })
    await tap('Manage in the store')
    expect(countReads()).toBe(0)

    core.state.subscription = createAppStoreSubscription('cancelled')
    closeSheet()
    await flushPromises()

    expect(countReads()).toBe(1)
    expect(listStoreRows(app)).toEqual(['Renew Plus', 'Change plan', 'Manage in the store'])
    await wait(10_000)
    expect(countReads()).toBe(2)
  })
})

describe('a subscription of another store on an iPhone', () => {
  const CANCEL = ['Cancel subscription']

  beforeEach(startAsIPhone)

  it.each([
    ['active in Google Play', createPlaySubscription('active'), CANCEL],
    ['cancelled in Google Play', createPlaySubscription('cancelled'), []],
    ['of Google Play whose payment failed', createPlaySubscription('paymentFailed'), CANCEL],
    ['of Google Play on hold', createPlaySubscription('onHold'), CANCEL],
    ['bought on the website', { ...createSubscription('active'), store: 'website' }, CANCEL],
    [
      'of the App Store that another person pays',
      { ...createAppStoreSubscription('active'), role: 'member' },
      [],
    ],
  ])('that is %s shows its plan, storage and usage, and no store', async (_kind, subscription, rows) => {
    const { app } = await openSubscription({ subscription })

    expect(readPlan(app)).toBe('Plus')
    expect(app.text()).toContain('12.4 GB of 20 GB')
    expect(app.get('[data-testid="usage"]').text()).toContain('42%')
    expect(listStoreRows(app)).toEqual(rows)
    for (const row of rows) await tap(row)
    expect(has(app, 'restore-purchases')).toBe(false)
    expect(document.body.textContent).not.toMatch(/Google|Play Store|in the store|website/i)
  })

  it('opens the terms and the privacy policy, and no other address', async () => {
    await openSubscription({ subscription: createPlaySubscription('active') })

    await tap('Terms of Use')
    await tap('Privacy Policy')

    expect(openedLinks).toEqual([STARTED_CORE.termsUrl, STARTED_CORE.privacyUrl])
    expect(openedInAppStore).toEqual([])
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

  it('rechecks a failed payment on the open subscription page', async () => {
    const { core, app } = await openSubscription({ subscription: createPlaySubscription('onHold') })
    core.state.subscription = createPlaySubscription('active')

    await wait(60_000)

    expect(app.text()).not.toContain('Payment failed')
  })

  it('rechecks a failed payment while the vault list is open and not once it is closed', async () => {
    const { core } = await startPhone({ subscription: createPlaySubscription('paymentFailed') })
    await tap(/, switch vault$/)
    const reads = core.countCalls(READ)
    await wait(60_000)
    expect(core.countCalls(READ)).toBe(reads + 1)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(readSheet()).toBe('')
    await wait(60_000)
    expect(core.countCalls(READ)).toBe(reads + 1)
  })

  it('is what reads the subscription: the opening of Google Play does not', async () => {
    const { countReads } = await openPage()

    await tap('Manage in the store')
    await wait(10_000)

    expect(countReads()).toBe(0)
  })

  it('reads the subscription again while the settings are open', async () => {
    const { core, app, countReads } = await openPage()
    core.state.subscription = createPlaySubscription('cancelled')

    await returnToApp()

    expect(countReads()).toBe(1)
    expect(listStoreRows(app)).toEqual(['Renew Plus', 'Change plan', 'Manage in the store'])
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
