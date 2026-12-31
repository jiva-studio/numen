import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { useChatArchive } from '../../model/useChatArchive'
import ChatsView from './ChatsView.vue'

const DAYS = [
  {
    start: 1,
    name: 'Yesterday',
    rows: [{ id: 'march', title: 'What to plant in March' }],
  },
]

const NO_SEARCH = { query: '', matches: [] }

const createArchive = () =>
  useChatArchive(chathistorytest.createMemoryArchive(), ref([]), {
    readRunReplies: () => Promise.resolve(new Map()),
  })

describe('the chats', () => {
  it('shows the title without a date or transcript text and opens the chat', async () => {
    const archive = createArchive()
    const view = mount(ChatsView, { props: { days: DAYS, archive, ...NO_SEARCH } })
    expect(view.get('h2').text()).toBe('Yesterday')
    expect(view.get('.chats-view__row').text()).toBe('What to plant in March')
    expect(view.text()).not.toContain('Peas and kale.')
    await view.get('.chats-view__row').trigger('click')
    expect(view.emitted('open')).toEqual([['march']])
  })

  it('offers to start a chat while there are none', async () => {
    const archive = createArchive()
    await archive.catalogue.load()
    const view = mount(ChatsView, { props: { days: [], archive, ...NO_SEARCH } })
    await flushPromises()
    const hasOptions = () => view.find('[aria-label="Chat options"]').exists()
    expect(hasOptions()).toBe(false)
    await view.get('.chats-view__note button').trigger('click')
    expect(view.emitted('new-chat')).toHaveLength(1)

    await view.setProps({ days: DAYS })
    expect(hasOptions()).toBe(false)
  })

  it('lists the matches of a query in place of the chats, and opens the one tapped', async () => {
    const target = { kind: 'chat' as const, chatId: 'march', messageId: 'reply' }
    const excerpt = [{ text: 'Peas and kale.', isMatch: false }]
    const view = mount(ChatsView, {
      props: {
        days: DAYS,
        archive: createArchive(),
        query: 'peas',
        matches: [{ target, title: 'What to plant in March', when: 'Yesterday', excerpt }],
      },
    })
    expect(view.find('.chats-view__row').exists()).toBe(false)
    expect(view.find('h2').exists()).toBe(false)
    expect(view.find('input').exists()).toBe(false)
    await view.get('.chats-view__result').trigger('click')
    expect(view.emitted('target')).toEqual([[target]])

    await view.setProps({ matches: [], isSearchPending: true })
    expect(view.text()).not.toContain('No matches')
    await view.setProps({ isSearchPending: false })
    expect(view.text()).toContain('No matches')
  })
})
