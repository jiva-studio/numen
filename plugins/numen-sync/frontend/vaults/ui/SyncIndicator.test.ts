import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import type { StatusChange, SyncPhase, Vault } from '../api/vaults'
import { createSyncState } from '../model/sync'
import { t } from '../../lib/t'
import SyncIndicator from './SyncIndicator.vue'
import { createStatusSource, NO_TRANSFER } from '../../testing/vaultFixture'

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

const render = async (vaults: Vault[], phase: SyncPhase = 'synced') => {
  const state = createSyncState(createStatusSource(vaults, phase))
  const wrapper = mount(SyncIndicator, { props: { state }, attachTo: document.body })
  await flushPromises()
  return { wrapper }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SyncIndicator', () => {
  it('says the vaults sync without a percent, which the ring of each vault shows', async () => {
    const { wrapper } = await render(
      [
        createVault({ id: 'a', phase: 'syncing', syncedBytes: 100, totalBytes: 200 }),
        createVault({ id: 'b', phase: 'syncing', syncedBytes: 260, totalBytes: 400 }),
      ],
      'syncing',
    )

    expect(wrapper.get('.sync-badge__label').text()).toBe(t('badge.syncing'))
    expect(wrapper.text()).not.toContain('%')
  })

  it('shows the synced state when no vault syncs', async () => {
    const { wrapper } = await render([createVault()])

    expect(wrapper.text()).toContain('Synced')
    expect(wrapper.text()).not.toContain('%')
  })

  it('lists every synced vault with its state and progress when clicked', async () => {
    const { wrapper } = await render([
      createVault({ id: 'a', name: 'Busy', phase: 'syncing', syncedBytes: 50, totalBytes: 200 }),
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
    expect(header.get('.sync-indicator__title').text()).toBe(t('vaults.title'))
    expect(header.get('button').attributes('aria-label')).toBe(t('vaults.close'))
  })

  it('shows the close word as a tooltip on hover', async () => {
    const { wrapper } = await render([createVault()])
    await wrapper.find('.sync-indicator__trigger').trigger('click')

    await wrapper.get('.sync-indicator__close-btn').trigger('mouseenter')

    expect(document.body.textContent).toContain(t('vaults.close'))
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

    expect(wrapper.get('.sync-indicator__body').text()).toBe(t('vaults.none'))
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
          stopReason: '',
          subscriptionChanges: 0,
          catalogChanges: 0,
        },
        phase: isSyncChosen ? 'synced' : 'none',
        vaults,
      }),
    })
    state.currentVault.set(NOTES)
    const wrapper = mount(SyncIndicator, { props: { state }, attachTo: document.body })
    mounted.push(wrapper)
    await flushPromises()
    return { wrapper }
  }

  it('says Not syncing in place of the badge', async () => {
    const { wrapper } = await renderWithVault([createVault({ id: 'work', name: 'Work' })])

    expect(wrapper.get('.sync-indicator__trigger').text()).toBe(t('status.notSyncing'))
    expect(wrapper.find('.sync-badge').exists()).toBe(false)
  })

  it('lists the vault first with Click to start syncing, then the synced vaults', async () => {
    const { wrapper } = await renderWithVault([createVault({ id: 'work', name: 'Work' })])

    await wrapper.get('.sync-indicator__trigger').trigger('click')

    const rows = wrapper.findAll('[role="dialog"] li')
    expect(rows.map((one) => one.text())).toStrictEqual([
      expect.stringContaining('Notes'),
      expect.stringContaining('Work'),
    ])
    expect(rows[0]?.text()).toContain('Click to start syncing')
  })

  it('asks to sync the vault on a click on its row and keeps the list open', async () => {
    const { wrapper } = await renderWithVault([])

    await wrapper.get('.sync-indicator__trigger').trigger('click')
    await wrapper.get('.sync-indicator__start').trigger('click')

    expect(wrapper.emitted('sync')).toHaveLength(1)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
  })

  it('shows nothing while Numen Sync is not chosen on this device', async () => {
    const { wrapper } = await renderWithVault([], false)

    expect(wrapper.find('.unsynced-vault').exists()).toBe(false)
    expect(wrapper.find('.sync-indicator__trigger').exists()).toBe(false)
  })
})

describe('SyncIndicator with removals that wait for an answer', () => {
  const PAUSED = createVault({
    id: 'a',
    name: 'Papers',
    phase: 'paused',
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

    findButton(t('removeFiles.keep'))?.click()
    await flushPromises()

    expect(wrapper.emitted('resolve')).toEqual([['a', 'p1', 'keep']])
  })

  it('removes the files only after the person confirms the question', async () => {
    const wrapper = await openPopover()

    findButton(t('removeFiles.action'))?.click()
    await flushPromises()
    expect(wrapper.emitted('resolve')).toBeUndefined()
    expect(document.body.textContent).toContain(t('removeFiles.question', { name: 'Papers' }))

    const confirm = [...document.body.querySelectorAll('[role="alertdialog"] button')].find(
      (one) => one.textContent?.trim() === t('removeFiles.action'),
    ) as HTMLButtonElement | undefined
    confirm?.click()
    await flushPromises()

    expect(wrapper.emitted('resolve')).toEqual([['a', 'p1', 'remove']])
  })
})
