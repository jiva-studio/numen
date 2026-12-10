import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Vault, VaultsClient } from '../api/vaults'
import { createSyncState } from '../model/sync'
import { WORDS as words } from '../words'
import SyncIndicator from './SyncIndicator.vue'
import { NO_TRANSFER } from './testing/vaultFixture'

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  id: 'Test',
  name: 'Test',
  path: '/vaults/Test',
  state: 'connected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

const createClient = (vaults: Vault[]) => ({
  getStatus: vi.fn<VaultsClient['getStatus']>(() =>
    Promise.resolve({ hasIdentity: true, isSyncChosen: true, isReachable: true, items: [] }),
  ),
  listVaults: vi.fn<VaultsClient['listVaults']>(() => Promise.resolve({ vaults })),
})

const render = async (vaults: Vault[]) => {
  const state = createSyncState(createClient(vaults))
  state.start()
  const wrapper = mount(SyncIndicator, { props: { state }, attachTo: document.body })
  await flushPromises()
  return { wrapper, state }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SyncIndicator', () => {
  it('says the vaults sync without a percent, which the ring of each vault shows', async () => {
    const { wrapper, state } = await render([
      createVault({ id: 'a', syncing: true, syncedBytes: 100, totalBytes: 200 }),
      createVault({ id: 'b', syncing: true, syncedBytes: 260, totalBytes: 400 }),
    ])

    expect(wrapper.get('.sync-badge__label').text()).toBe(words.syncingLabel)
    expect(wrapper.text()).not.toContain('%')
    state.stop()
  })

  it('shows the synced state when no vault syncs', async () => {
    const { wrapper, state } = await render([createVault()])

    expect(wrapper.text()).toContain('Synced')
    expect(wrapper.text()).not.toContain('%')
    state.stop()
  })

  it('lists every synced vault with its state and progress when clicked', async () => {
    const { wrapper, state } = await render([
      createVault({ id: 'a', name: 'Busy', syncing: true, syncedBytes: 50, totalBytes: 200 }),
      createVault({ id: 'b', name: 'Calm' }),
    ])
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)

    await wrapper.find('.sync-indicator__trigger').trigger('click')

    expect(wrapper.get('.sync-indicator__title').text()).toBe('Synced vaults')
    const rows = wrapper.findAll('[role="dialog"] li')
    expect(rows).toHaveLength(2)
    expect(rows[0]?.text()).toContain('Busy')
    expect(rows[0]?.find('[role="progressbar"]').attributes('aria-valuenow')).toBe('25')
    expect(rows[1]?.text()).toContain('Calm')
    expect(rows[1]?.text()).not.toContain('Connecting')
    state.stop()
  })

  it('shows a header with the title and a close button named by the words', async () => {
    const { wrapper, state } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    const header = wrapper.get('.sync-indicator__header')
    expect(header.get('.sync-indicator__title').text()).toBe(words.vaultsTitle)
    expect(header.get('button').attributes('aria-label')).toBe(words.close)
    state.stop()
  })

  it('shows the close word as a tooltip on hover', async () => {
    const { wrapper, state } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    await wrapper.get('.sync-indicator__close-btn').trigger('mouseenter')

    expect(document.body.textContent).toContain(words.close)
    wrapper.unmount()
    state.stop()
  })

  it('closes the popover with its close button', async () => {
    const { wrapper, state } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    await wrapper.get('.sync-indicator__close-btn').trigger('click')

    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    state.stop()
  })

  it('says no vault is synced under the header when there is none', async () => {
    const { wrapper, state } = await render([])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    expect(wrapper.get('.sync-indicator__body').text()).toBe(words.noVaultsTitle)
    state.stop()
  })
})

describe('SyncIndicator while the window shows a vault that does not sync', () => {
  const NOTES = { id: 'notes', name: 'Notes' }
  const mounted: { unmount: () => void }[] = []

  afterEach(() => {
    for (const wrapper of mounted.splice(0)) wrapper.unmount()
  })

  const renderWithVault = async (vaults: Vault[], isSyncChosen = true) => {
    const client = createClient(vaults)
    client.getStatus.mockResolvedValue({
      hasIdentity: true,
      isSyncChosen,
      isReachable: true,
      items: [],
    })
    const state = createSyncState(client)
    state.currentVault.set(NOTES)
    state.start()
    const wrapper = mount(SyncIndicator, { props: { state }, attachTo: document.body })
    mounted.push(wrapper)
    await flushPromises()
    return { wrapper, state }
  }

  it('shows the vault as not syncing with the hint to sync it, and no badge while no vault syncs', async () => {
    const { wrapper, state } = await renderWithVault([])

    const item = wrapper.get('.unsynced-vault__trigger')
    expect(item.text()).toBe(words.notSyncing)
    expect(item.attributes('aria-label')).toBe(words.syncVaultHint)
    await item.trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')?.textContent?.trim()).toBe(
      words.syncVaultHint,
    )
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
    state.stop()
  })

  it('shows the badge too while another vault syncs', async () => {
    const { wrapper, state } = await renderWithVault([createVault({ id: 'work', name: 'Work' })])

    expect(wrapper.find('.unsynced-vault').exists()).toBe(true)
    expect(wrapper.get('.sync-badge__label').text()).toBe(words.syncedLabel)
    state.stop()
  })

  it('asks to sync the vault on every click and opens no popover', async () => {
    const { wrapper, state } = await renderWithVault([])

    await wrapper.get('.unsynced-vault__trigger').trigger('click')
    await wrapper.get('.unsynced-vault__trigger').trigger('click')

    expect(wrapper.emitted('sync')).toHaveLength(2)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    state.stop()
  })

  it('shows nothing while Numen Sync is not chosen on this device', async () => {
    const { wrapper, state } = await renderWithVault([], false)

    expect(wrapper.find('.unsynced-vault').exists()).toBe(false)
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
    state.stop()
  })
})
