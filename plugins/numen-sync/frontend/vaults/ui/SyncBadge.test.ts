import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SyncBadge from './SyncBadge.vue'
import { t } from '../../lib/t'

describe('SyncBadge', () => {
  it('pings the dot and names the state while synchronizing', () => {
    const wrapper = mount(SyncBadge, { props: { phase: 'syncing' } })

    const badge = wrapper.get('.sync-badge')
    expect(badge.get('.sync-badge__dot').classes()).toContain('sync-badge__dot--syncing')
    expect(badge.find('svg').exists()).toBe(false)
    expect(badge.get('.sync-badge__label').text()).toBe(t('badge.syncing'))
    expect(badge.attributes('role')).toBe('status')
    expect(badge.attributes('aria-label')).toBe(t('badge.syncingDetail'))
  })

  it('keeps the dot still when synced and when waiting', () => {
    for (const phase of ['synced', 'waiting'] as const) {
      const wrapper = mount(SyncBadge, { props: { phase } })

      expect(wrapper.get('.sync-badge__dot').classes()).not.toContain('sync-badge__dot--syncing')
    }
  })

  it('renders the synced indicator once synchronization completes', () => {
    const wrapper = mount(SyncBadge, {
      props: { phase: 'synced' },
    })

    const badge = wrapper.find('.sync-badge')
    expect(badge.exists()).toBe(true)
    expect(badge.find('.sync-badge__dot').exists()).toBe(true)
    expect(badge.find('.sync-badge__label').text()).toBe(t('badge.synced'))
    expect(badge.attributes('aria-label')).toBe(t('badge.syncedDetail'))
  })

  it('names a wait for the server, a stopped sync, a conflict and a paused deletion instead of Synced', () => {
    const cases = [
      ['waiting', t('status.waiting')],
      ['notSyncing', t('status.notSyncing')],
      ['conflict', t('status.problem')],
      ['paused', t('status.paused')],
    ] as const
    for (const [phase, text] of cases) {
      const wrapper = mount(SyncBadge, { props: { phase } })

      expect(wrapper.get('.sync-badge__label').text()).toBe(text)
      expect(wrapper.get('.sync-badge').attributes('aria-label')).toBe(text)
    }
  })

  it('names the error that stops the sync in its detail', () => {
    const wrapper = mount(SyncBadge, {
      props: { phase: 'notSyncing', reason: 'This device was revoked' },
    })

    expect(wrapper.get('.sync-badge__label').text()).toBe('Not syncing')
    expect(wrapper.get('.sync-badge').attributes('aria-label')).toBe(
      'Not syncing: This device was revoked',
    )
  })

  it('renders nothing while no vault syncs', () => {
    const wrapper = mount(SyncBadge, {
      props: { phase: 'none' },
    })

    expect(wrapper.find('.sync-badge').exists()).toBe(false)
  })
})

describe('SyncBadge while the Sync key rotates', () => {
  it('names the update of the Sync key', () => {
    const wrapper = mount(SyncBadge, { props: { phase: 'updatingKey' } })

    expect(wrapper.get('.sync-badge__label').text()).toBe('Updating Sync key')
    expect(wrapper.get('.sync-badge').attributes('aria-label')).toBe('Updating Sync key')
  })
})
