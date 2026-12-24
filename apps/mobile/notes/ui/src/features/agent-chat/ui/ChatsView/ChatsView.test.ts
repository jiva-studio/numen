import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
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
    const view = mount(ChatsView, { props: { chats: CHATS } })
    expect(view.get('.chats-view__row').text()).toBe('What to plant in MarchYesterday')
    expect(view.text()).not.toContain('Peas and kale.')
    await view.get('.chats-view__row').trigger('click')
    expect(view.emitted('open')).toEqual([['march']])
  })
})
