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
  it('show each chat by its title, its time and its last words, and open it', async () => {
    const view = mount(ChatsView, { props: { chats: CHATS } })
    expect(view.get('.chats-view__row').text()).toBe(
      'What to plant in MarchYesterdayPeas and kale.',
    )
    await view.get('.chats-view__row').trigger('click')
    expect(view.emitted('open')).toEqual([['march']])
  })
})
