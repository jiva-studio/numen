import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { SETTINGS_IDENTITY_PAGE, SETTINGS_OPEN_COMMAND } from '@numen/plugin-sdk'
import {
  createMockHostServices,
  createMockNoticeHost,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate, SYNC_VIEW } from './index'
import { WORDS } from './words'
import { NO_TRANSFER } from './testing/vaultFixture'

const CHECKOUT_URL = 'https://pay.example/checkout/abc'

interface Server {
  hasIdentity: boolean
  isBackedUp?: boolean
  isSyncChosen?: boolean
  connected?: string[]
  phase?: 'none' | 'active'
}

const NOTES = { id: 'v1', name: 'Notes' }

const getVaults = (server: Server) =>
  (server.connected ?? []).map((id) => ({
    id,
    name: NOTES.name,
    path: `/vaults/${id}`,
    state: 'connected',
    lastSyncedAt: '',
    conflictCount: 0,
    remoteId: `r-${id}`,
    ...NO_TRANSFER,
    problem: '',
  }))

const listVaults = (server: Server): Response => Response.json({ vaults: getVaults(server) })

const connectVault = (server: Server, init: RequestInit | undefined): Response => {
  const request = JSON.parse(String(init?.body)) as { vaultId: string }
  server.connected = [...(server.connected ?? []), request.vaultId]
  return Response.json({})
}

const refuseNoIdentity = (): Response =>
  Response.json({ code: 'requirement_unmet', message: 'No identity' }, { status: 412 })

const stubServer = (server: Server) => {
  const fetchStub = vi.fn((url: string | URL | Request, init?: RequestInit) => {
    const method = String(url).split('/').at(-1)
    switch (method) {
      case 'GetStatus':
        return Promise.resolve(
          Response.json({
            hasIdentity: server.hasIdentity,
            isSyncChosen: server.isSyncChosen ?? server.hasIdentity,
            isReachable: true,
            items: [],
            subscriptionChanges: 0,
            catalogChanges: 0,
          }),
        )
      case 'WatchStatus':
        return Promise.resolve(
          new Response(
            `data: ${JSON.stringify({
              status: {
                hasIdentity: server.hasIdentity,
                isSyncChosen: server.isSyncChosen ?? server.hasIdentity,
                isReachable: true,
                items: [],
                subscriptionChanges: 0,
                catalogChanges: 0,
              },
              vaults: getVaults(server),
            })}\n\n`,
            { headers: { 'Content-Type': 'text/event-stream' } },
          ),
        )
      case 'ListVaults':
        return Promise.resolve(listVaults(server))
      case 'ListRemoteVaults':
        return Promise.resolve(Response.json({ vaults: [] }))
      case 'ConnectVault':
        return Promise.resolve(connectVault(server, init))
      case 'ListShares':
      case 'ListReceived':
        return Promise.resolve(
          server.hasIdentity ? Response.json({ shares: [] }) : refuseNoIdentity(),
        )
      case 'GetSubscription':
        return Promise.resolve(
          Response.json({
            hasIdentity: server.hasIdentity,
            isSyncChosen: server.hasIdentity,
            phase: server.phase ?? 'none',
            periodEndAt: '',
            writesEndAt: '',
            deleteAt: '',
            plan: '',
            quotaBytes: 0,
            usedBytes: 0,
          }),
        )
      case 'ListPlans':
        return Promise.resolve(
          Response.json({
            plans: [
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
                quotaBytes: 100 * 2 ** 30,
                priceCents: 1000,
                currency: 'USD',
                period: 'month',
              },
            ],
          }),
        )
      case 'GetOrCreateIdentity':
        return Promise.resolve(
          server.hasIdentity
            ? Response.json({ isBackedUp: server.isBackedUp ?? true })
            : refuseNoIdentity(),
        )
      case 'CreateCheckout':
        return Promise.resolve(Response.json({ checkoutUrl: CHECKOUT_URL }))
      default:
        return Promise.resolve(
          Response.json({ code: 'internal', message: 'unknown' }, { status: 500 }),
        )
    }
  })
  vi.stubGlobal('fetch', fetchStub)
  return fetchStub
}

const setup = (server: Server = { hasIdentity: true }) => {
  stubServer(server)
  const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
  activate(context, createMockHostServices())
  const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never)
  return { context, wrapper }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('the sync plugin frontend', () => {
  it('registers the sync status view', () => {
    const { context } = setup()

    expect(context.getRegisteredSlotViews().map((one) => one.id)).toStrictEqual([SYNC_VIEW])
    expect(SYNC_VIEW).toBe('sync')
  })

  it('shows synced in the title bar when the device has an identity, with no license', async () => {
    const { wrapper } = setup()

    await vi.advanceTimersByTimeAsync(0)

    expect(wrapper.find('.sync-badge__label').text()).toBe(WORDS.syncedLabel)
  })

  it('shows nothing in the title bar when the device has no identity', async () => {
    const { wrapper } = setup({ hasIdentity: false })

    await vi.advanceTimersByTimeAsync(0)

    expect(wrapper.find('.sync-badge').exists()).toBe(false)
  })

  it('follows the identity of the device when the status stream opens again', async () => {
    const server: Server = { hasIdentity: true }
    const { wrapper } = setup(server)
    await vi.advanceTimersByTimeAsync(0)

    server.hasIdentity = false
    await vi.advanceTimersByTimeAsync(10_000)

    expect(wrapper.find('.sync-badge').exists()).toBe(false)
  })

  it('stops asking the backend when the plugin context is disposed', async () => {
    const server: Server = { hasIdentity: true }
    const { context, wrapper } = setup(server)
    await vi.advanceTimersByTimeAsync(0)

    context.dispose()
    server.hasIdentity = false
    await vi.advanceTimersByTimeAsync(60_000)

    expect(wrapper.find('.sync-badge__label').text()).toBe(WORDS.syncedLabel)
  })

  it('says the sync server is not available, opens the settings of the plugin, and recovers when the server answers', async () => {
    const stub = stubServer({ hasIdentity: true })
    let isUp = false
    const answer = stub.getMockImplementation()
    stub.mockImplementation((url) =>
      isUp || !String(url).endsWith('GetSubscription')
        ? (answer?.(url) as Promise<Response>)
        : Promise.resolve(Response.json({ code: 'unavailable', message: 'down' }, { status: 503 })),
    )
    const context = createMockPluginContext({
      pluginId: 'md.numen.tools.sync',
      initialSettings: { server: 'https://sync.numen.md' },
    })
    const host = createMockHostServices()
    activate(context, host)
    const card = context.getRegisteredSettingsViews().find((one) => one.id === 'subscription')
    const wrapper = mount(card?.component as never)
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(wrapper.text()).toContain('The sync server is not available.')

    await wrapper
      .findAll('button')
      .find((one) => one.text() === 'Open the settings')
      ?.trigger('click')
    expect(host.ui.commands.getRuns()).toStrictEqual([
      {
        command: SETTINGS_OPEN_COMMAND,
        target: undefined,
        itemId: undefined,
        values: { plugin: 'md.numen.tools.sync' },
      },
    ])

    isUp = true
    await vi.advanceTimersByTimeAsync(30_000)
    await flushPromises()

    expect(wrapper.findAll('button').some((one) => one.text() === 'Choose a plan')).toBe(true)
    wrapper.unmount()
  })

  it('opens the payment page of the chosen plan through the identity of the plugin when the person buys', async () => {
    const { context } = setup()
    const card = context.getRegisteredSettingsViews().find((one) => one.id === 'subscription')
    const wrapper = mount(card?.component as never)
    await vi.advanceTimersByTimeAsync(0)
    await flushPromises()

    await wrapper
      .findAll('button')
      .find((one) => one.text() === 'Choose a plan')
      ?.trigger('click')
    await flushPromises()
    Array.from(document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button'))
      .find((one) => one.textContent.trim() === 'Subscribe')
      ?.click()
    await flushPromises()

    expect(context.getOpenedAddresses()).toStrictEqual([CHECKOUT_URL])
    wrapper.unmount()
  })
})

describe('the title bar while the window shows a vault that does not sync', () => {
  const setupWithVault = (server: Server) => {
    stubServer(server)
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    const notices = createMockNoticeHost()
    const host = createMockHostServices({ notices })
    host.vault.vaults.setState({ vaults: [NOTES], current: NOTES })
    activate(context, host)
    const wrapper = mount(context.getRegisteredSlotViews()[0]?.component as never)
    return { context, host, notices, wrapper }
  }

  it('shows the vault as not syncing and offers to sync it where Numen Sync is chosen', async () => {
    const { context, wrapper } = setupWithVault({ hasIdentity: true })
    await vi.advanceTimersByTimeAsync(0)

    expect(wrapper.get('.sync-indicator__trigger').text()).toBe(WORDS.notSyncing)
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
    context.dispose()
  })

  it('syncs the vault from its row in the list and then shows the sync state', async () => {
    const server: Server = { hasIdentity: true, phase: 'active' }
    const { context, wrapper } = setupWithVault(server)
    await vi.advanceTimersByTimeAsync(0)

    await wrapper.get('.sync-indicator__trigger').trigger('click')
    await wrapper.get('.sync-indicator__start').trigger('click')
    await vi.advanceTimersByTimeAsync(0)
    await flushPromises()

    expect(server.connected).toStrictEqual([NOTES.id])
    expect(wrapper.find('.unsynced-vault').exists()).toBe(false)
    expect(wrapper.get('.sync-badge__label').text()).toBe(WORDS.syncedLabel)
    context.dispose()
  })

  it('opens Identity and licenses from the row of the vault while the account has no plan, with no error', async () => {
    const server: Server = { hasIdentity: true, phase: 'none' }
    const { context, host, notices, wrapper } = setupWithVault(server)
    await vi.advanceTimersByTimeAsync(0)

    await wrapper.get('.sync-indicator__trigger').trigger('click')
    await wrapper.get('.sync-indicator__start').trigger('click')
    await vi.advanceTimersByTimeAsync(0)
    await flushPromises()

    expect(host.ui.commands.getRuns()).toStrictEqual([
      {
        command: SETTINGS_OPEN_COMMAND,
        target: undefined,
        itemId: undefined,
        values: { page: SETTINGS_IDENTITY_PAGE },
      },
    ])
    expect(server.connected).toBeUndefined()
    expect(notices.getShown()).toStrictEqual([])
    expect(wrapper.get('.sync-indicator__trigger').text()).toBe(WORDS.notSyncing)
    context.dispose()
  })

  it.each([
    ['Numen Sync is not chosen on this device', { hasIdentity: true, isSyncChosen: false }],
    ['the device has no identity', { hasIdentity: false }],
  ])('shows nothing while %s', async (_case, server: Server) => {
    const { context, wrapper } = setupWithVault(server)
    await vi.advanceTimersByTimeAsync(0)

    expect(wrapper.find('.unsynced-vault').exists()).toBe(false)
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
    context.dispose()
  })
})

describe('the Sync tab of the plugin settings on a device with no identity', () => {
  const mountCard = async (id: string) => {
    stubServer({ hasIdentity: false })
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    const host = createMockHostServices()
    activate(context, host)
    const card = context.getRegisteredSettingsViews().find((one) => one.id === id)
    const wrapper = mount(card?.component as never)
    await vi.advanceTimersByTimeAsync(0)
    await flushPromises()
    return { context, host, wrapper }
  }

  it('shows nothing in the card vaults', async () => {
    const { context, wrapper } = await mountCard('vaults')

    expect(wrapper.text()).toBe('')
    wrapper.unmount()
    context.dispose()
  })

  it('says so in the card shares and opens the page "Identity and licenses" from its button', async () => {
    const { context, host, wrapper } = await mountCard('shares')

    expect(wrapper.get('.empty-block__title').text()).toBe(WORDS.noIdentity)
    const button = wrapper.findAll('button').find((one) => one.text() === 'Create identity')
    await button?.trigger('click')

    expect(host.ui.commands.getRuns()).toStrictEqual([
      {
        command: SETTINGS_OPEN_COMMAND,
        target: undefined,
        itemId: undefined,
        values: { page: 'identity' },
      },
    ])
    wrapper.unmount()
    context.dispose()
  })

  it('offers no button in the card on the page "Identity and licenses"', async () => {
    const { context, wrapper } = await mountCard('subscription')

    expect(wrapper.text()).toContain(WORDS.noIdentity)
    expect(wrapper.findAll('button').map((one) => one.text())).not.toContain('Create identity')
    wrapper.unmount()
    context.dispose()
  })
})
