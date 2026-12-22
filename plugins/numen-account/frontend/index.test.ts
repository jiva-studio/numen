import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { SETTINGS_OPEN_COMMAND } from '@numen/plugin-sdk'
import {
  createMockDialogHost,
  createMockHostServices,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { BackupGateDialog } from './identity'
import { activate, SUBSCRIPTION_VIEW } from './index'
import { WORDS } from './words'

const CHECKOUT_URL = 'https://pay.example/checkout/abc'

interface Server {
  readonly hasIdentity: boolean
  readonly isBackedUp?: boolean
}

const PLANS = [
  {
    id: 'basic',
    name: 'Basic',
    quotaBytes: 10 * 2 ** 30,
    priceCents: 500,
    currency: 'USD',
    period: 'month',
  },
  {
    id: 'plus',
    name: 'Plus',
    isRecommended: true,
    quotaBytes: 100 * 2 ** 30,
    priceCents: 1000,
    currency: 'USD',
    period: 'month',
  },
]

const refuseNoIdentity = (): Response =>
  Response.json({ code: 'requirement_unmet', message: 'No identity' }, { status: 412 })

const answer = (server: Server, method: string | undefined): Response => {
  if (!server.hasIdentity) return refuseNoIdentity()
  switch (method) {
    case 'GetAccountState':
      return Response.json({ hasIdentity: true, account: 'abcd', isDeleted: false })
    case 'GetSubscription':
      return Response.json({
        hasIdentity: true,
        isChosen: true,
        phase: 'none',
        periodEndAt: '',
        writesEndAt: '',
        deleteAt: '',
        plan: '',
        quotaBytes: 0,
        usedBytes: 0,
      })
    case 'ListPlans':
      return Response.json({ plans: PLANS })
    case 'CreateCheckout':
      return Response.json({ checkoutUrl: CHECKOUT_URL })
    case 'GetOrCreateIdentity':
      return Response.json({ isBackedUp: server.isBackedUp ?? true })
    default:
      return Response.json({ code: 'internal', message: 'unknown' }, { status: 500 })
  }
}

const stubServer = (server: Server) => {
  const fetchStub = vi.fn((url: string | URL | Request) =>
    Promise.resolve(answer(server, String(url).split('/').at(-1))),
  )
  vi.stubGlobal('fetch', fetchStub)
  return fetchStub
}

const mountCard = async (server: Server) => {
  stubServer(server)
  const context = createMockPluginContext({ pluginId: 'md.numen.account' })
  const dialogs = createMockDialogHost()
  activate(context, createMockHostServices({ dialogs }))
  const card = context.getRegisteredSettingsViews().find((one) => one.id === SUBSCRIPTION_VIEW)
  const wrapper = mount(card?.component as never)
  await vi.advanceTimersByTimeAsync(0)
  await flushPromises()
  return { context, wrapper, dialogs }
}

const choosePlan = async (wrapper: Awaited<ReturnType<typeof mountCard>>['wrapper']) => {
  await wrapper
    .findAll('button')
    .find((one) => one.text() === 'Choose a plan')
    ?.trigger('click')
  await flushPromises()
  Array.from(document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button'))
    .find((one) => one.textContent.trim() === 'Subscribe')
    ?.click()
  await flushPromises()
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('the Numen Account plugin frontend', () => {
  it('registers the subscription card on the page of the identity', () => {
    stubServer({ hasIdentity: true })
    const context = createMockPluginContext({ pluginId: 'md.numen.account' })

    activate(context, createMockHostServices())

    expect(context.getRegisteredSettingsViews().map((one) => one.id)).toStrictEqual([
      SUBSCRIPTION_VIEW,
    ])
    context.dispose()
  })

  it('says the account server is not available, opens the settings of the plugin, and recovers when the server answers', async () => {
    const stub = stubServer({ hasIdentity: true })
    let isUp = false
    const reply = stub.getMockImplementation()
    stub.mockImplementation((url) =>
      isUp || !String(url).endsWith('GetSubscription')
        ? (reply?.(url) as Promise<Response>)
        : Promise.resolve(Response.json({ code: 'unavailable', message: 'down' }, { status: 503 })),
    )
    const context = createMockPluginContext({
      pluginId: 'md.numen.account',
      initialSettings: { server: 'https://account.numen.md' },
    })
    const host = createMockHostServices()
    activate(context, host)
    const card = context.getRegisteredSettingsViews().find((one) => one.id === SUBSCRIPTION_VIEW)
    const wrapper = mount(card?.component as never)
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(wrapper.text()).toContain('The account server is not available.')

    await wrapper
      .findAll('button')
      .find((one) => one.text() === 'Open the settings')
      ?.trigger('click')
    expect(host.ui.commands.getRuns()).toStrictEqual([
      {
        command: SETTINGS_OPEN_COMMAND,
        target: undefined,
        itemId: undefined,
        values: { plugin: 'md.numen.account' },
      },
    ])

    isUp = true
    await vi.advanceTimersByTimeAsync(30_000)
    await flushPromises()

    expect(wrapper.findAll('button').some((one) => one.text() === 'Choose a plan')).toBe(true)
    wrapper.unmount()
  })

  it('opens the payment page of the chosen plan through the identity of the plugin when the person buys', async () => {
    const { context, wrapper } = await mountCard({ hasIdentity: true })

    await choosePlan(wrapper)

    expect(context.getOpenedAddresses()).toStrictEqual([CHECKOUT_URL])
    wrapper.unmount()
  })

  it('asks to back up the identity first and opens no payment page while the backup is not made', async () => {
    const { context, wrapper, dialogs } = await mountCard({ hasIdentity: true, isBackedUp: false })

    await choosePlan(wrapper)

    expect(dialogs.getOpened().at(-1)?.component).toBe(BackupGateDialog)
    expect(context.getOpenedAddresses()).toStrictEqual([])
    wrapper.unmount()
  })

  it('shows that this device has no identity and offers no button', async () => {
    const { context, wrapper } = await mountCard({ hasIdentity: false })

    expect(wrapper.text()).toContain(WORDS.noIdentity)
    expect(wrapper.findAll('button').map((one) => one.text())).not.toContain('Create identity')
    wrapper.unmount()
    context.dispose()
  })
})
