/**
 * The used allowance over the whole application: the list of vaults and the identity of the phone. The native half, the
 * preferences of the phone and the core's side of the wire are stood in for; the core answers a read of the usage when
 * the test says so.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import type { Usage } from '@/entities/usage'
import { COMPUTER_IDENTITY, COMPUTER_WORDS } from '@/shared/testing/identityWire'
import { answerOpenStream } from '@/shared/testing/openStream'
import App from './App.vue'
import { startMobileApp } from './startMobileApp'

const phone = vi.hoisted(() => ({
  preferences: new Map<string, string>(),
  core: {
    addListener: async () => ({ remove: async () => undefined }),
    getPurchases: async () => ({ purchases: [] }),
    getOffers: async () => ({ offers: [] }),
    setDarkMode: async () => undefined,
    start: async () => ({
      port: 45123,
      dir: '/data',
      token: 't0ken',
      syncService: 'test.sync.service',
      accountService: 'test.account.service',
      computeService: 'test.compute.service',
      chatHistoryService: 'test.chat-history.service',
      termsUrl: 'https://example.com/terms',
      privacyUrl: 'https://example.com/privacy',
      computePrivacyUrl: 'https://example.com/compute/privacy',
      subscriptionsUrl: 'https://example.com/subscriptions',
      appVersion: '1.4.0',
    }),
  },
}))

vi.mock('@capacitor/core', async (importOriginal) => {
  const original = await importOriginal<typeof Capacitor>()
  return {
    ...original,
    Capacitor: { ...original.Capacitor, isNativePlatform: () => true },
    registerPlugin: () => phone.core,
  }
})

vi.mock('@capacitor/preferences', () => ({
  Preferences: {
    get: async ({ key }: { key: string }) => ({ value: phone.preferences.get(key) ?? null }),
    set: async ({ key, value }: { key: string; value: string }) => {
      phone.preferences.set(key, value)
    },
    remove: async ({ key }: { key: string }) => {
      phone.preferences.delete(key)
    },
  },
}))

const PHONE_IDENTITY = {
  accountFingerprint: '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1',
  deviceFingerprint: '1234 5678 9ABC DEF0 1234 5678 9ABC DEF0',
}

const createUsage = (percent: number): Usage => ({ percent, resetsAt: '2027-01-13T21:38:47Z' })

const createJson = (value: object): Response =>
  new Response(JSON.stringify(value), { headers: { 'content-type': 'application/json' } })

function stubCore(phoneState: { identity?: object } = { identity: PHONE_IDENTITY }) {
  let identity: object | undefined = phoneState.identity
  let reads = 0
  const waiting: ((response: Response) => void)[] = []
  const answers: Partial<Record<string, () => object>> = {
    OpenStreamPort: () => ({ port: 45199 }),
    GetVaultState: () => ({ id: 'vault-1', name: 'numen' }),
    ListVaults: () => ({ vaults: [{ id: 'vault-1', name: 'numen', path: '/data/vault' }] }),
    GetIdentity: () => (identity === undefined ? {} : { identity }),
    CreateIdentity: () => {
      identity = COMPUTER_IDENTITY
      return { identity }
    },
  }
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const method = request.url.split('/').pop() ?? ''
    if (method.startsWith('Watch')) return answerOpenStream(init?.signal ?? request.signal)
    if (method === 'GetUsage') {
      reads += 1
      return new Promise<Response>((resolve) => waiting.push(resolve))
    }
    return createJson(answers[method]?.() ?? {})
  })
  return {
    countReads: () => reads,
    answerLastRead: async (usage: Usage): Promise<void> => {
      const resolve = waiting.pop()
      if (!resolve) throw new Error('no read waits for an answer')
      resolve(createJson(usage))
      await flushPromises()
    },
  }
}

const mounted: VueWrapper[] = []

async function startApp(): Promise<VueWrapper> {
  const app = mount(App, { attachTo: document.body })
  mounted.push(app)
  await flushPromises()
  return app
}

async function openVaults(app: VueWrapper): Promise<void> {
  await app.get('button[aria-label="numen, switch vault"]').trigger('click')
  await flushPromises()
}

const findAccountSummary = () =>
  document.querySelector('[role="dialog"] [data-testid="account-summary"]')

function closeApps(): void {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-23T12:00:00Z') })
  phone.preferences.clear()
})

afterEach(() => {
  closeApps()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('the used allowance in the application', () => {
  it('is not read at the start of an app without an identity, and is read once one is made', async () => {
    const core = stubCore({})
    await startApp()
    expect(core.countReads()).toBe(0)

    const services = await startMobileApp()
    await services.identity.createIdentity(COMPUTER_WORDS)
    await flushPromises()

    expect(core.countReads()).toBe(1)
  })

  it('is read at the start of the app and shown in the list of vaults at once after a restart', async () => {
    const core = stubCore()
    await startApp()
    expect(core.countReads()).toBe(1)
    await core.answerLastRead(createUsage(42))
    closeApps()

    const restarted = await startApp()
    expect(core.countReads()).toBe(2)
    await openVaults(restarted)

    expect(findAccountSummary()?.textContent).toContain('42% used')
  })
})
