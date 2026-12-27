import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SyncBadge from './SyncBadge.vue'
import { WORDS } from '../../words'

describe('SyncBadge', () => {
  it('pings the dot and names the state while synchronizing', () => {
    const wrapper = mount(SyncBadge, { props: { phase: 'syncing' } })

    const badge = wrapper.get('.sync-badge')
    expect.soft(badge.get('.sync-badge__dot').classes()).toContain('sync-badge__dot--syncing')
    expect.soft(badge.find('svg').exists()).toBe(false)
    expect.soft(badge.get('.sync-badge__label').text()).toBe(WORDS.syncingLabel)
    expect.soft(badge.attributes('role')).toBe('status')
    expect.soft(badge.attributes('aria-label')).toBe(WORDS.syncingDetail)
  })

  it('keeps the dot still when synced and when waiting', () => {
    for (const phase of ['synced', 'waiting'] as const) {
      const wrapper = mount(SyncBadge, { props: { phase } })

      expect.soft(wrapper.get('.sync-badge__dot').classes()).not.toContain('sync-badge__dot--syncing')
    }
  })

  it('renders the synced indicator once synchronization completes', () => {
    const wrapper = mount(SyncBadge, {
      props: { phase: 'synced' },
    })

    const badge = wrapper.find('.sync-badge')
    expect.soft(badge.exists()).toBe(true)
    expect.soft(badge.find('.sync-badge__dot').exists()).toBe(true)
    expect.soft(badge.find('.sync-badge__label').text()).toBe(WORDS.syncedLabel)
    expect.soft(badge.attributes('aria-label')).toBe(WORDS.syncedDetail)
  })

  it('names a wait for the server, a stopped sync, a conflict and a paused deletion instead of Synced', () => {
    const cases = [
      ['waiting', WORDS.statusWaiting],
      ['notSyncing', WORDS.statusNotSyncing],
      ['conflict', WORDS.statusProblem],
      ['paused', WORDS.statusPaused],
    ] as const
    for (const [phase, text] of cases) {
      const wrapper = mount(SyncBadge, { props: { phase } })

      expect.soft(wrapper.get('.sync-badge__label').text()).toBe(text)
      expect.soft(wrapper.get('.sync-badge').attributes('aria-label')).toBe(text)
    }
  })

  it('names the error that stops the sync in its detail', () => {
    const wrapper = mount(SyncBadge, {
      props: { phase: 'notSyncing', reason: 'This device was revoked' },
    })

    expect.soft(wrapper.get('.sync-badge__label').text()).toBe('Not syncing')
    expect.soft(wrapper.get('.sync-badge').attributes('aria-label')).toBe(
      'Not syncing: This device was revoked',
    )
  })

  it('renders nothing while no vault syncs', () => {
    const wrapper = mount(SyncBadge, {
      props: { phase: 'none' },
    })

    expect.soft(wrapper.find('.sync-badge').exists()).toBe(false)
  })
})

describe('SyncBadge while the Sync key rotates', () => {
  it('names the update of the Sync key', () => {
    const wrapper = mount(SyncBadge, { props: { phase: 'updatingKey' } })

    expect.soft(wrapper.get('.sync-badge__label').text()).toBe('Updating Sync key')
    expect.soft(wrapper.get('.sync-badge').attributes('aria-label')).toBe('Updating Sync key')
  })
})
