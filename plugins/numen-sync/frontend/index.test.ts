import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { SETTINGS_IDENTITY_PAGE, SETTINGS_OPEN_COMMAND } from '@numen/plugin-sdk'
import {
  createMockHostServices,
  createMockNoticeHost,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate, SYNC_VIEW } from './index'
import { t } from './lib/t'
import { NO_TRANSFER } from './testing/vaultFixture'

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
            stopReason: '',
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
                stopReason: '',
                subscriptionChanges: 0,
                catalogChanges: 0,
              },
              phase: (server.isSyncChosen ?? server.hasIdentity) ? 'synced' : 'none',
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
          }),
        )
      case 'GetOrCreateIdentity':
        return Promise.resolve(
          server.hasIdentity
            ? Response.json({ isBackedUp: server.isBackedUp ?? true })
            : refuseNoIdentity(),
        )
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
  const context = createMockPluginContext({ pluginId: 'md.numen.sync' })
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

    expect(wrapper.find('.sync-badge__label').text()).toBe(t('badge.synced'))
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

    expect(wrapper.find('.sync-badge__label').text()).toBe(t('badge.synced'))
  })
})

describe('the title bar while the window shows a vault that does not sync', () => {
  const setupWithVault = (server: Server) => {
    stubServer(server)
    const context = createMockPluginContext({ pluginId: 'md.numen.sync' })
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

    expect(wrapper.get('.sync-indicator__trigger').text()).toBe(t('status.notSyncing'))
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
    expect(wrapper.get('.sync-badge__label').text()).toBe(t('badge.synced'))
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
    expect(wrapper.get('.sync-indicator__trigger').text()).toBe(t('status.notSyncing'))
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
    const context = createMockPluginContext({ pluginId: 'md.numen.sync' })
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

    expect(wrapper.get('.empty-block__title').text()).toBe(t('identity.none'))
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
})
