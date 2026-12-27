/**
 * The ended subscription in the whole application: in the list of vaults and in the settings in the same words, read
 * from the account server only for a person who has an identity and chose the server. The native half and the core
 * behind `fetch` are stood in for.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { tap, tapTestId } from '@/testing/settings/appScreen'
import { createSubscription } from '@/testing/settings/phone'
import { createPhoneCore, PHONE_IDENTITY, STARTED_CORE, type PhoneCoreState } from '@/testing/settings/phoneCore'
import App from './App.vue'

const phone = vi.hoisted(() => ({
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
  Preferences: { get: async () => ({ value: null }), set: async () => undefined },
}))

const TITLE = 'Subscription ended'
const TEXT = 'Changes stay on this device. The cloud deletes your synced vaults on 12/04/2027.'
const ENDED = { subscription: createSubscription('readOnly') }
const GET_SUBSCRIPTION = 'test.account.service/GetSubscription'

let app: VueWrapper | undefined

async function openVaults(state: Partial<PhoneCoreState>) {
  const core = createPhoneCore(state)
  vi.stubGlobal('fetch', core.fetch)
  app = mount(App, { attachTo: document.body })
  await flushPromises()
  await tap(/, switch vault$/)
  return core
}

const readVaults = (): string => document.querySelector('[role="dialog"]')?.textContent ?? ''
const readSettings = (): string => app?.get('[data-testid="settings-screen"]').text() ?? ''

beforeEach(() => {
  phone.native.start = async () => STARTED_CORE
})

afterEach(() => {
  app?.unmount()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

describe('an ended subscription', () => {
  it('has the same words in the list of vaults, the settings and the Subscription page', async () => {
    await openVaults(ENDED)
    expect(readVaults()).toContain(TITLE)
    expect(readVaults()).toContain(TEXT)

    await tapTestId('open-settings')
    expect(readSettings()).toContain(TITLE)
    expect(readSettings()).toContain(TEXT)

    await tapTestId('settings-subscription')
    expect(readSettings()).toContain(TITLE)
    expect(readSettings()).toContain(TEXT)
  })

  it('opens the Subscription page from the list of vaults', async () => {
    await openVaults(ENDED)

    await tap(/^Subscription ended/)

    expect(app?.get('[data-testid="settings-screen"] h1').text()).toBe('Subscription')
  })

  it('is shown in the list of vaults when no vault is synced', async () => {
    await openVaults({ ...ENDED, isVaultSynced: false, remoteVaults: { vaults: [] } })

    expect(readVaults()).toContain(TITLE)
  })

  it('stays in the list of vaults after it was dismissed in the settings', async () => {
    await openVaults(ENDED)
    await tapTestId('open-settings')
    await tap(`Dismiss: ${TITLE}`)
    expect(readSettings()).not.toContain(TITLE)

    await tap('Back')
    await tap(/, switch vault$/)

    expect(readVaults()).toContain(TITLE)
  })
})

describe('the read of the subscription by the list of vaults', () => {
  it('does not happen on a phone without an identity', async () => {
    const core = await openVaults({ ...ENDED, identity: undefined })

    expect(core.countCalls(GET_SUBSCRIPTION)).toBe(0)
    expect(readVaults()).not.toContain(TITLE)
  })

  it('does not choose the account server for a person who did not', async () => {
    const core = await openVaults({
      identity: PHONE_IDENTITY,
      subscription: { ...createSubscription('none'), isChosen: false },
    })

    expect(core.countCalls(GET_SUBSCRIPTION)).toBe(2)
    expect(core.countCalls('test.account.service/ListPlans')).toBe(0)
  })
})
