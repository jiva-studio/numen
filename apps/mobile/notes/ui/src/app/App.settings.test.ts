/**
 * The settings in the whole application: every row stands with its line in the first frame, and a later answer changes
 * it in place. The native half, the preferences of the phone and the core behind `fetch` are stood in for; the core
 * holds its answers back until the test gives them.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { getLanguage, setLanguage } from '@numen/ui'
import {
  closeSettings,
  listRowElements,
  listSections,
  openSettings,
  readLine,
  SECTION_IDS,
  tap,
  tapTestId,
} from '@/testing/settings/appScreen'
import {
  createPhoneCore,
  NO_NETWORK,
  PHONE_IDENTITY,
  STARTED_CORE,
  type PhoneCore,
  type PhoneCoreState,
} from '@/testing/settings/phoneCore'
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

const mounted: VueWrapper[] = []

async function startApp(core: PhoneCore): Promise<VueWrapper> {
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

const readRows = (app: VueWrapper, testId: string): string[] =>
  app.findAll(`[data-testid="${testId}"]`).map((row) => row.text())

const isSearchSwitchOn = (app: VueWrapper): string | undefined =>
  app.get('[data-testid="search-settings"] [role="switch"]').attributes('aria-checked')

beforeEach(() => {
  phone.native.start = async () => STARTED_CORE
  phone.preferences.clear()
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-23T12:00:00Z') })
})

afterEach(() => {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('the language chosen on the phone', () => {
  afterEach(() => setLanguage('en'))

  it('changes the open page at once and stays when the application starts again', async () => {
    const { app } = await startPhone()
    await openSettings('appearance')

    await tap(/^Language/)
    await tap('Русский')

    expect(app.get('[data-testid="settings-screen"] h1').text()).toBe('Внешний вид')
    app.unmount()
    mounted.length = 0
    setLanguage('en')

    await startPhone()

    expect(getLanguage()).toBe('ru')
  })
})

describe('an action of the settings that fails', () => {
  it('shows one toast over the open page', async () => {
    const { app } = await startPhone()
    await openSettings('agent')
    vi.stubGlobal('fetch', () => Promise.reject(new TypeError('Failed to fetch')))

    await tap(/Max Steps/)
    await tap('50')

    const toasts = [...document.querySelectorAll('[role="alert"]')]
    expect(toasts.map((toast) => toast.textContent)).toEqual([
      'Setting not savedNumen is not responding',
    ])
    expect(app.get('[data-testid="settings-screen"] h1').text()).toBe('Numen Agent')
  })
})

describe('the first page of the settings', () => {
  it('has every row with its line on the first opening, before the core answers again', async () => {
    const { core, app } = await startPhone()
    const answers = core.hold()

    await openSettings()

    expect(listSections(app)).toEqual(SECTION_IDS)
    expect(readLine(app, 'account')).toBe('3F2A … 84D1')
    expect(readLine(app, 'search')).toBe('On')
    const rows = listRowElements(app)

    await answers.answer()
    await flushPromises()

    expect(listRowElements(app)).toEqual(rows)
    expect(readLine(app, 'account')).toBe('3F2A … 84D1')
    expect(readLine(app, 'search')).toBe('On')
    expect(readLine(app, 'subscription')).toBe('Plus')
  })

  it('offers an identity and a plan at once on a phone the core says has no identity', async () => {
    const { core, app } = await startPhone({ identity: undefined })
    core.hold()

    await openSettings()

    expect(readLine(app, 'account')).toBe('Create identity')
    expect(readLine(app, 'subscription')).toBe('No plan')
  })

  it('has no line for the identity and the subscription before the core answered at all', async () => {
    const core = createPhoneCore({ identity: undefined })
    const identity = core.hold('GetIdentity')
    const app = await startApp(core)

    await openSettings()
    expect(readLine(app, 'account')).toBe('')
    expect(readLine(app, 'subscription')).toBe('')

    await identity.answer()
    expect(readLine(app, 'account')).toBe('Create identity')
    expect(readLine(app, 'subscription')).toBe('No plan')
  })

  it('keeps the identity it knows when a later read of it fails', async () => {
    const core = createPhoneCore()
    const app = await startApp(core)
    vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) =>
      String(input instanceof Request ? input.url : input).endsWith('/GetIdentity')
        ? Promise.reject(new TypeError('Failed to fetch'))
        : core.fetch(input, init),
    )

    await openSettings()

    expect(readLine(app, 'account')).toBe('3F2A … 84D1')
  })

  it('stacks the missing backup of the identity at once', async () => {
    const { core, app } = await startPhone({ identity: { ...PHONE_IDENTITY, isBackedUp: false } })
    core.hold()

    await openSettings()

    expect(app.get('[data-testid="settings-screen"]').text()).toContain('Back up your identity')
  })

  it('does not say the sync of the last vault for the vault opened after it', async () => {
    const { core, app } = await startPhone()
    await openSettings()
    await vi.waitFor(() => expect(readLine(app, 'sync')).toBe('Synced'))
    await closeSettings(app)
    await tap(/, switch vault$/)
    await tap(/Garden/)
    await vi.waitFor(() =>
      expect(app.find('button[aria-label="Garden, switch vault"]').exists()).toBe(true),
    )
    core.hold()

    await openSettings()

    expect(readLine(app, 'sync')).not.toBe('Synced')
  })
})

const listBusyVaults = (app: VueWrapper): (string | undefined)[] =>
  app
    .findAll('[data-testid="phone-vault"]')
    .filter((row) => row.find('[role="status"][aria-label="Loading vaults"]').exists())
    .map((row) => row.attributes('data-vault-name'))

describe('the sections of the settings before the core answers again', () => {
  it('lists the devices of the identity', async () => {
    const { core, app } = await startPhone()
    core.hold()

    await openSettings('account')

    expect(readRows(app, 'device')).toEqual([
      expect.stringContaining('Pixel 8'),
      expect.stringContaining('MacBook Air'),
    ])
  })

  it('says which device joined the identity', async () => {
    const { core, app } = await startPhone({ hasJoinedDevice: true })
    core.hold()

    await openSettings('account')

    expect(app.text()).toContain('Studio iMac joined the identity 22 December')
  })

  it('offers no new identity while it is not known whether the phone has one', async () => {
    const core = createPhoneCore({ identity: undefined })
    const identity = core.hold('GetIdentity')
    const app = await startApp(core)

    await openSettings('account')
    expect(app.find('[data-testid="create-identity"]').exists()).toBe(false)

    await identity.answer()
    expect(app.find('[data-testid="create-identity"]').exists()).toBe(true)
  })

  it('lists the vaults of the phone, and says of none that it is only on the phone before its sync is known', async () => {
    const core = createPhoneCore()
    const status = core.hold('WatchStatus')
    const app = await startApp(core)
    const answers = core.hold()

    await openSettings('vaults')

    expect(
      app.findAll('[data-testid="phone-vault"]').map((row) => row.attributes('data-vault-name')),
    ).toEqual(['numen', 'Garden'])
    expect(app.text()).not.toContain('Offline')
    expect(listBusyVaults(app)).toEqual(['numen', 'Garden'])

    await answers.answer()
    await status.answer()
    await vi.waitFor(() =>
      expect(readRows(app, 'phone-vault')).toEqual([
        expect.stringContaining('Synced'),
        expect.stringContaining('Offline'),
      ]),
    )
    expect(listBusyVaults(app)).toEqual([])
  })

  it('lists the vaults in the cloud it listed on the last opening', async () => {
    const { core, app } = await startPhone()
    await openSettings('vaults')
    expect(readRows(app, 'remote-vault')).toEqual([expect.stringContaining('Recipes')])
    await closeSettings(app)
    core.hold()

    await openSettings('vaults')

    expect(readRows(app, 'remote-vault')).toEqual([expect.stringContaining('Recipes')])
  })

  it('shows semantic search on', async () => {
    const { core, app } = await startPhone()
    core.hold()

    await openSettings('search')

    expect(isSearchSwitchOn(app)).toBe('true')
  })

  it('lists the stored vectors it listed on the last opening', async () => {
    const { core, app } = await startPhone()
    await openSettings('search')
    expect(readRows(app, 'vector-recipe')).toEqual([expect.stringContaining('Numen Compute')])
    await closeSettings(app)
    core.hold()

    await openSettings('search')

    expect(readRows(app, 'vector-recipe')).toEqual([expect.stringContaining('Numen Compute')])
  })

  it('says that the cloud data is deleted and offers no second deletion', async () => {
    const { core, app } = await startPhone()
    await openSettings('account')
    await tapTestId('delete-cloud-data')
    await tap('Delete')
    await closeSettings(app)
    core.hold()

    await openSettings('account')

    expect(app.text()).toContain('The cloud data of this identity is deleted. Syncing is stopped.')
    expect(app.find('[data-testid="delete-cloud-data"]').exists()).toBe(false)
  })
})

describe('the settings read again', () => {
  const getMaxSteps = (app: VueWrapper): string =>
    app.get('[data-setting="md.numen.agents.numen/maxSteps"]').text()

  it('shows the last value of a setting at once and changes it in place', async () => {
    const { core, app } = await startPhone()
    await openSettings('agent')
    await closeSettings(app)
    core.state.settings['md.numen.agents.numen'] = { maxSteps: 100 }
    const answers = core.hold()

    await openSettings('agent')
    expect(getMaxSteps(app)).toContain('25')
    const row = app.get('[data-setting="md.numen.agents.numen/maxSteps"]').element

    await answers.answer()
    expect(getMaxSteps(app)).toContain('100')
    expect(app.get('[data-setting="md.numen.agents.numen/maxSteps"]').element).toBe(row)
  })

  it('shows a value changed elsewhere after the person chose another one', async () => {
    const { core, app } = await startPhone()
    await openSettings('agent')
    await tap(/^Max Steps/)
    await tap('50')
    await closeSettings(app)
    core.state.settings['md.numen.agents.numen'] = { maxSteps: 100 }

    await openSettings('agent')

    expect(getMaxSteps(app)).toContain('100')
  })

  it('keeps semantic search off when a slower read says it is on', async () => {
    const { core, app } = await startPhone()
    const slow = core.hold('GetSettings')
    await openSettings('search')
    slow.stop()

    app.get<HTMLElement>('[data-testid="search-settings"] [role="switch"]').element.click()
    await flushPromises()
    await slow.answer()
    expect(isSearchSwitchOn(app)).toBe('false')

    await tap('Back')
    expect(readLine(app, 'search')).toBe('Off')
  })

  it('does not bring back an identity deleted while a slower read waits', async () => {
    const { core, app } = await startPhone()
    const slow = core.hold('GetIdentity')
    await openSettings('account')
    slow.stop()

    await tap(/^Delete identity/)
    await tap('Delete')
    await slow.answer()

    expect(app.find('[data-testid="create-identity"]').exists()).toBe(true)
    await tap('Back')
    expect(readLine(app, 'account')).toBe('Create identity')
    expect(readLine(app, 'subscription')).toBe('No plan')
  })
})

describe('the start of the app', () => {
  it('refreshes the subscription once without asking for plans or cloud vaults', async () => {
    const { core } = await startPhone()

    expect(core.countCalls('GetIdentity')).toBeGreaterThan(0)
    expect(core.countCalls('test.account.service/GetSubscription')).toBe(1)
    expect(core.countCalls('test.account.service/ListPlans')).toBe(0)
    expect(core.countCalls('test.sync.service/ListRemoteVaults')).toBe(0)
  })

  it('shows the settings of a phone without a network with every row', async () => {
    const { app } = await startPhone({
      subscription: NO_NETWORK,
      plans: NO_NETWORK,
      usage: NO_NETWORK,
      remoteVaults: NO_NETWORK,
    })

    await openSettings()

    expect(listSections(app)).toEqual(SECTION_IDS)
    expect(readLine(app, 'subscription')).toBe('')
  })

  it('writes the language of the phone for dictation, and the one chosen in Settings', async () => {
    const { core, app } = await startPhone()
    const readWritten = () => core.getRequests('WriteSettings').map((one) => one['settings'])

    expect(readWritten()).toEqual([[{ keyPath: ['app', 'speech', 'language'], value: '"en"' }]])
    await openSettings()
    expect(readLine(app, 'dictation')).toBe('English')
    await tapTestId('settings-dictation')
    expect(app.get('[data-setting="app/speech.provider"]').text()).toContain('Local')
    await tap(/^Speech recognition/)
    await tap('Numen Pro')
    expect(readWritten().at(-1)).toEqual([
      { keyPath: ['app', 'speech', 'provider'], value: '"md.numen.compute"' },
    ])
    expect(app.get('[data-setting="app/speech.provider"]').text()).toContain('Numen Pro')
    app.get<HTMLButtonElement>('[data-setting="app/speech.language"]').element.click()
    await flushPromises()
    expect(app.get('[data-testid="settings-screen"] h1').text()).toBe('Dictation language')
    await app.get('[data-testid="settings-screen"] input').setValue('brazilian')
    await tap('Brazilian Portuguese')

    expect(readWritten().at(-1)).toEqual([
      { keyPath: ['app', 'speech', 'language'], value: '"pt-BR"' },
    ])
    await tap('Back')
    await tap('Back')
    expect(readLine(app, 'dictation')).toBe('Brazilian Portuguese')
  })
})
