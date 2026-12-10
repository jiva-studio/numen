import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import type { StatusChange, Vault } from '../api/vaults'
import { createSyncState } from '../model/sync'
import { WORDS as words } from '../words'
import SyncIndicator from './SyncIndicator.vue'
import { createStatusSource, NO_TRANSFER } from './testing/vaultFixture'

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

const render = async (vaults: Vault[]) => {
  const state = createSyncState(createStatusSource(vaults))
  const wrapper = mount(SyncIndicator, { props: { state }, attachTo: document.body })
  await flushPromises()
  return { wrapper }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SyncIndicator', () => {
  it('says the vaults sync without a percent, which the ring of each vault shows', async () => {
    const { wrapper } = await render([
      createVault({ id: 'a', syncing: true, syncedBytes: 100, totalBytes: 200 }),
      createVault({ id: 'b', syncing: true, syncedBytes: 260, totalBytes: 400 }),
    ])

    expect(wrapper.get('.sync-badge__label').text()).toBe(words.syncingLabel)
    expect(wrapper.text()).not.toContain('%')
  })

  it('shows the synced state when no vault syncs', async () => {
    const { wrapper } = await render([createVault()])

    expect(wrapper.text()).toContain('Synced')
    expect(wrapper.text()).not.toContain('%')
  })

  it('lists every synced vault with its state and progress when clicked', async () => {
    const { wrapper } = await render([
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
  })

  it('shows a header with the title and a close button named by the words', async () => {
    const { wrapper } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    const header = wrapper.get('.sync-indicator__header')
    expect(header.get('.sync-indicator__title').text()).toBe(words.vaultsTitle)
    expect(header.get('button').attributes('aria-label')).toBe(words.close)
  })

  it('shows the close word as a tooltip on hover', async () => {
    const { wrapper } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    await wrapper.get('.sync-indicator__close-btn').trigger('mouseenter')

    expect(document.body.textContent).toContain(words.close)
    wrapper.unmount()
  })

  it('closes the popover with its close button', async () => {
    const { wrapper } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    await wrapper.get('.sync-indicator__close-btn').trigger('click')

    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('says no vault is synced under the header when there is none', async () => {
    const { wrapper } = await render([])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    expect(wrapper.get('.sync-indicator__body').text()).toBe(words.noVaultsTitle)
  })
})

describe('SyncIndicator while the window shows a vault that does not sync', () => {
  const NOTES = { id: 'notes', name: 'Notes' }
  const mounted: { unmount: () => void }[] = []

  afterEach(() => {
    for (const wrapper of mounted.splice(0)) wrapper.unmount()
  })

  const renderWithVault = async (vaults: Vault[], isSyncChosen = true) => {
    const state = createSyncState({
      change: shallowRef<StatusChange | undefined>({
        status: {
          hasIdentity: true,
          isSyncChosen,
          isReachable: true,
          items: [],
          subscriptionChanges: 0,
        },
        vaults,
      }),
    })
    state.currentVault.set(NOTES)
    const wrapper = mount(SyncIndicator, { props: { state }, attachTo: document.body })
    mounted.push(wrapper)
    await flushPromises()
    return { wrapper }
  }

  it('shows the vault as not syncing with the hint to sync it, and no badge while no vault syncs', async () => {
    const { wrapper } = await renderWithVault([])

    const item = wrapper.get('.unsynced-vault__trigger')
    expect(item.text()).toBe(words.notSyncing)
    expect(item.attributes('aria-label')).toBe(words.syncVaultHint)
    await item.trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')?.textContent?.trim()).toBe(
      words.syncVaultHint,
    )
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
  })

  it('shows the badge too while another vault syncs', async () => {
    const { wrapper } = await renderWithVault([createVault({ id: 'work', name: 'Work' })])

    expect(wrapper.find('.unsynced-vault').exists()).toBe(true)
    expect(wrapper.get('.sync-badge__label').text()).toBe(words.syncedLabel)
  })

  it('asks to sync the vault on every click and opens no popover', async () => {
    const { wrapper } = await renderWithVault([])

    await wrapper.get('.unsynced-vault__trigger').trigger('click')
    await wrapper.get('.unsynced-vault__trigger').trigger('click')

    expect(wrapper.emitted('sync')).toHaveLength(2)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('shows nothing while Numen Sync is not chosen on this device', async () => {
    const { wrapper } = await renderWithVault([], false)

    expect(wrapper.find('.unsynced-vault').exists()).toBe(false)
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
  })
})

describe('SyncIndicator with removals that wait for an answer', () => {
  const PAUSED = createVault({
    id: 'a',
    name: 'Papers',
    pausedDeletions: { id: 'p1', count: 6, tracked: 10, direction: 'send' },
  })

  const openPopover = async () => {
    const { wrapper } = await render([PAUSED])
    await wrapper.find('.sync-indicator__trigger').trigger('click')
    return wrapper
  }

  const findButton = (name: string): HTMLButtonElement | undefined =>
    [...document.body.querySelectorAll('button')].find((one) => one.textContent?.trim() === name)

  it('keeps the files of the vault when the person chooses Keep the files', async () => {
    const wrapper = await openPopover()

    findButton(words.keepFiles)?.click()
    await flushPromises()

    expect(wrapper.emitted('resolve')).toEqual([['a', 'p1', 'keep']])
  })

  it('removes the files only after the person confirms the question', async () => {
    const wrapper = await openPopover()

    findButton(words.removeFiles)?.click()
    await flushPromises()
    expect(wrapper.emitted('resolve')).toBeUndefined()
    expect(document.body.textContent).toContain(words.removeFilesQuestion('Papers'))

    const confirm = [...document.body.querySelectorAll('[role="alertdialog"] button')].find(
      (one) => one.textContent?.trim() === words.removeFiles,
    ) as HTMLButtonElement | undefined
    confirm?.click()
    await flushPromises()

    expect(wrapper.emitted('resolve')).toEqual([['a', 'p1', 'remove']])
  })
})
