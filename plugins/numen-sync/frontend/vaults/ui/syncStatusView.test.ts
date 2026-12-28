import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import { createStatusSource, NO_TRANSFER } from '../../testing/vaultFixture'
import { t } from '../../lib/t'
import { createSyncState } from '../model/sync'
import { createSyncView } from './syncStatusView'

it('shows the state of the sync and sends the answer for paused deletions', async () => {
  const vault = {
    id: 'v1',
    name: 'Papers',
    path: '/vaults/Papers',
    state: 'connected',
    lastSyncedAt: '',
    conflictCount: 0,
    remoteId: '',
    ...NO_TRANSFER,
    phase: 'paused',
    pausedDeletions: { id: 'p1', count: 6, tracked: 10, direction: 'send' },
    problem: '',
  } as const
  const state = createSyncState(createStatusSource([vault], 'paused'))
  const resolve = vi.fn(() => Promise.resolve())
  state.setResolveAction(resolve)
  const wrapper = mount(createSyncView(state), { attachTo: document.body })

  expect(wrapper.get('.sync-badge__label').text()).toBe(t('status.paused'))

  await wrapper.get('.sync-indicator__trigger').trigger('click')
  await wrapper
    .findAll('button')
    .find((one) => one.text() === t('removeFiles.keep'))
    ?.trigger('click')
  await flushPromises()

  expect(resolve).toHaveBeenCalledExactlyOnceWith('v1', 'p1', 'keep')
  wrapper.unmount()
})
