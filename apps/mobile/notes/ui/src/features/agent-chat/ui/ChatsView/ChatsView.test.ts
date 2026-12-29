import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { useChatArchive } from '../../model/useChatArchive'
import ChatsView from './ChatsView.vue'

const CHATS = [
  {
    id: 'march',
    title: 'What to plant in March',
    when: 'Yesterday',
    turns: [{ isMine: false, text: 'Peas and kale.' }],
  },
]

const createArchive = () =>
  useChatArchive(chathistorytest.createMemoryArchive(), ref([]), {
    readRunReplies: () => Promise.resolve(new Map()),
  })

describe('the chats', () => {
  it('shows the title and time without transcript text and opens the chat', async () => {
    const archive = createArchive()
    const view = mount(ChatsView, { props: { chats: CHATS, archive } })
    expect(view.get('.chats-view__row').text()).toBe('What to plant in MarchYesterday')
    expect(view.text()).not.toContain('Peas and kale.')
    await view.get('.chats-view__row').trigger('click')
    expect(view.emitted('open')).toEqual([['march']])
  })

  it('offers only to start a chat while there are none, and the search and the options with the first', async () => {
    const archive = createArchive()
    await archive.catalogue.load()
    const view = mount(ChatsView, { props: { chats: [], archive } })
    await flushPromises()
    const hasControls = () => [
      view.find('input').exists(),
      view.find('[aria-label="Chat options"]').exists(),
    ]
    expect(hasControls()).toEqual([false, false])
    await view.get('.chats-view__note button').trigger('click')
    expect(view.emitted('new-chat')).toHaveLength(1)

    await view.setProps({ chats: CHATS })
    expect(hasControls()).toEqual([true, true])
  })
})
