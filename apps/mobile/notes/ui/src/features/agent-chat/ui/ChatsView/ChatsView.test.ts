import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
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

describe('the chats', () => {
  it('shows the title and time without transcript text and opens the chat', async () => {
    const archive = useChatArchive(chathistorytest.createMemoryArchive(), ref([]), {
      readRunReplies: () => Promise.resolve(new Map()),
    })
    const view = mount(ChatsView, { props: { chats: CHATS, archive } })
    expect(view.get('.chats-view__row').text()).toBe('What to plant in MarchYesterday')
    expect(view.text()).not.toContain('Peas and kale.')
    await view.get('.chats-view__row').trigger('click')
    expect(view.emitted('open')).toEqual([['march']])
  })
})
