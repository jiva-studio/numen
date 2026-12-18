import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ChatPage from './ChatPage.vue'

const CHAT = {
  id: 'march',
  title: 'Peas',
  when: 'Now',
  turns: [
    { isMine: true, text: 'Add peas' },
    { isMine: false, text: '', action: 'note write Seeds', path: 'Seeds.md' },
  ],
}

describe('a chat page', () => {
  it('shows the title and the turns, and opens the note a turn changed', async () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [] } })
    expect(page.get('.chat-page__title').text()).toBe('Peas')
    expect(page.get('.message-bubble').text()).toBe('Add peas')
    await page.get('.reply-text__button').trigger('click')
    expect(page.emitted('open')).toEqual([['Seeds.md']])
  })

  it('shows the model the agent answers with, and a tap on it asks to choose another', async () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [], modelTitle: 'Heron' } })
    const model = page.get('button[aria-label="Model: Heron"]')
    await model.trigger('click')
    expect(page.emitted('choose-model')).toHaveLength(1)
  })

  it('grows the reply the agent is giving under the turns, with the step it runs', () => {
    const page = mount(ChatPage, {
      props: {
        chat: CHAT,
        files: [],
        live: { step: 'search Beds', text: 'Peas go', isRunning: true },
      },
    })
    expect(page.get('.chat-page__step').text()).toBe('search Beds')
    expect(page.findAll('.reply-text__text').at(-1)?.text()).toBe('Peas go')
  })
})
