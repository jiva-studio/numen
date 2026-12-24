import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HomeViews from './HomeViews.vue'

const CHATS = [{ id: 'march', title: 'March', when: 'Now', turns: [] }]
const NOTES = {
  files: [],
  recent: [],
  fresh: '',
  query: '',
  textHits: new Map(),
  downloading: '',
  newTitle: '',
}
const PROPS = { notes: NOTES, chats: { rows: CHATS } }

describe('the views of a vault', () => {
  it('draw the plex, the notes and the chats, one in force, and pass on a chat opened', async () => {
    const views = mount(HomeViews, {
      props: { ...PROPS, modelValue: 'chats' },
      slots: { default: '<p class="plex">the plex</p>' },
    })
    expect(views.get('.plex').text()).toBe('the plex')
    expect(views.get('section[aria-label="Chats"]').attributes('inert')).toBeUndefined()
    await views.get('.chats-view__row').trigger('click')
    expect(views.emitted('open-chat')).toEqual([['march']])
  })

  it('pass on a note made from the notes', async () => {
    const views = mount(HomeViews, {
      props: {
        ...PROPS,
        modelValue: 'notes',
        notes: { ...NOTES, query: 'Seeds', newTitle: 'Seeds' },
      },
    })
    await views.get('[data-testid="create-note"]').trigger('click')
    expect(views.emitted('create-note')).toHaveLength(1)
  })
})
