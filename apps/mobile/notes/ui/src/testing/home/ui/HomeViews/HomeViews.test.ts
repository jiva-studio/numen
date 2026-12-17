import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HomeViews from './HomeViews.vue'

const VAULT = { id: 'garden', name: 'Garden', initial: 'G', hue: 4 as const, items: [] }
const CHATS = [{ id: 'march', title: 'March', when: 'Now', turns: [] }]

describe('the views of a vault', () => {
  it('draw the plex, the notes and the chats, one in force, and pass on a chat opened', async () => {
    const views = mount(HomeViews, {
      props: { vault: VAULT, recent: [], query: '', chats: CHATS, modelValue: 'chats' },
      slots: { default: '<p class="plex">the plex</p>' },
    })
    expect(views.get('.plex').text()).toBe('the plex')
    expect(views.get('section[aria-label="Chats"]').attributes('inert')).toBeUndefined()
    await views.get('.chats-view__row').trigger('click')
    expect(views.emitted('open-chat')).toEqual([['march']])
  })
})
