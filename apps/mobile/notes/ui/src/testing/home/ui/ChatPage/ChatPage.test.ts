import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ChatPage from './ChatPage.vue'

const VAULT = { id: 'garden', name: 'Garden', initial: 'G', hue: 4 as const, items: [] }
const CHAT = {
  id: 'march',
  title: 'Peas',
  when: 'Now',
  turns: [
    { isMine: true, text: 'Add peas' },
    { isMine: false, text: '', action: 'Added peas' },
  ],
}

describe('a chat page', () => {
  it('shows the title and the turns, and passes an undo on with the turn', async () => {
    const page = mount(ChatPage, { props: { chat: CHAT, vault: VAULT } })
    expect(page.get('.chat-page__title').text()).toBe('Peas')
    expect(page.get('.message-bubble').text()).toBe('Add peas')
    await page.findAll('.reply-text__button')[1]!.trigger('click')
    expect(page.emitted('undo')).toEqual([[1]])
  })
})
