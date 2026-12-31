import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { asValue } from '@numen/result'
import { browserClock } from '@numen/ui'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { useChats } from '@/features/agent-chat'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import HomeViews from './HomeViews.vue'

const DAYS = [{ start: 1, name: 'Today', rows: [{ id: 'march', title: 'March' }] }]
const NOTES = {
  files: [],
  recent: [],
  fresh: '',
  query: '',
  textHits: new Map(),
  downloading: '',
  newTitle: '',
}
const { archive } = useChats({
  history: chathistorytest.createMemoryArchive(),
  ask: () => Promise.resolve(asValue({ text: '' })),
  undo: () => Promise.resolve(asValue({ undone: [], kept: [] })),
  readRunReplies: () => Promise.resolve(new Map()),
  onRejected: () => undefined,
  getModel: () =>
    Promise.resolve(asValue({ connectionId: 'numen', value: 'local', title: 'Local' })),
  now: 'Now',
  vaultId: 'garden',
  clock: browserClock,
  storage: createMemoryStorage(),
})
const PROPS = { notes: NOTES, chats: { days: DAYS, archive } }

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
