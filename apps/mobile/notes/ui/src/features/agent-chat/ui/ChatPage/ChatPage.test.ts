import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ChatPage from './ChatPage.vue'

const CHAT = {
  id: 'march',
  title: 'Peas',
  when: 'Now',
  turns: [
    { isMine: true, text: 'Add peas' },
    { isMine: false, text: '', changes: [{ path: 'Seeds.md' }], run: 'run-seeds' },
  ],
}

describe('a chat page', () => {
  it('forwards a message link and identifies the selected reply by its stable id', async () => {
    const chatId = '11111111-1111-4111-8111-111111111111'
    const messageId = '22222222-2222-4222-8222-222222222222'
    const href = `numen://chat/${chatId}/${messageId}`
    const chat = {
      ...CHAT,
      id: chatId,
      turns: [{ isMine: false, messageId, text: `[Draft](${href})` }],
    }
    const page = mount(ChatPage, {
      props: { chat, files: [], target: { kind: 'chat', chatId, messageId } },
    })
    expect(page.get('.reply-text[aria-current="true"]').attributes('data-message-id')).toBe(messageId)
    await page.get('a').trigger('click')
    expect(page.emitted('follow-chat')).toEqual([[href]])
    expect(page.emitted('open')).toBeUndefined()
  })

  it('shows the title and the turns, and opens the note a turn changed', async () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [] } })
    expect(page.get('.chat-page__title').text()).toBe('Peas')
    expect(page.get('.message-bubble').text()).toBe('Add peas')
    expect(page.get('.chat-page__turns > .message-bubble').text()).toBe('Add peas')
    await page.get('li button').trigger('click')
    expect(page.emitted('open')).toEqual([['Seeds.md']])
  })

  it('offers Undo under each reply that changed a note, and names the run of the pressed one', async () => {
    const chat = {
      ...CHAT,
      turns: [
        { isMine: false, text: 'Added peas', run: 'run-peas' },
        { isMine: false, text: 'Peas go out in March' },
        { isMine: false, text: 'Added beans', run: 'run-beans' },
      ],
    }
    const page = mount(ChatPage, { props: { chat, files: [] } })
    const buttons = page.findAll('.chat-page__turns button')
    expect(buttons.map((button) => button.text())).toEqual(['Undo', 'Undo'])
    await buttons[0]?.trigger('click')
    expect(page.emitted('undo')).toEqual([['run-peas']])
  })

  it('shows the title as a heading that cannot be pressed', () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [] } })
    expect(page.get('h1').text()).toBe('Peas')
    expect(page.findAll('.chat-page__head button')).toHaveLength(0)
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
    expect(page.get('.chat-turn__prose').text()).toBe('Peas go')
  })

  it('keeps finished markup while the streamed turn completes a vault link', async () => {
    const chat = {
      ...CHAT,
      turns: [...CHAT.turns, { isMine: false, text: '**Finished**' }],
    }
    const page = mount(ChatPage, {
      props: {
        chat,
        files: [],
        live: { step: '', text: '[Seeds](numen:Seed', isRunning: true },
      },
    })
    const finished = page.get('strong').element
    expect(page.find('a').exists()).toBe(false)
    await page.setProps({
      live: { step: '', text: '[Seeds](numen:Seeds.md)', isRunning: true },
    })

    expect(page.get('strong').element).toBe(finished)
    await page.get('a').trigger('click')
    expect(page.emitted('open')).toEqual([['Seeds.md']])
  })

  // A production build of the page stops drawing on a template ref that Vue only warns about here.
  it('mounts with no warning from Vue', () => {
    const warn = vi.spyOn(console, 'warn')
    mount(ChatPage, { props: { chat: CHAT, files: [] } })
    expect(warn).not.toHaveBeenCalled()
    warn.mockRestore()
  })
})
