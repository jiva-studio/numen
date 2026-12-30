import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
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
    expect(page.get('.reply-text[aria-current="true"]').attributes('data-message-id')).toBe(
      messageId,
    )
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
    expect(page.get('.chat-page__turns').element.lastElementChild?.className).toBe(
      'chat-page__step',
    )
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

async function layOut(page: ReturnType<typeof mount>, scrollTop: number): Promise<HTMLElement> {
  // The page has opened its turns at their end by now.
  await flushPromises()
  const turns = page.get('.chat-page__turns').element as HTMLElement
  Object.defineProperties(turns, { clientHeight: { value: 400 }, scrollHeight: { value: 2000 } })
  turns.scrollTop = scrollTop
  return turns
}

describe('a chat page scrolled to an end of its turns', () => {
  const chat = {
    ...CHAT,
    turns: CHAT.turns.map((turn, at) => ({ ...turn, messageId: String(at) })),
  }
  const props = { chat, files: [], hasEarlier: true, hasLater: true }

  it('asks for the earlier messages once near the top', async () => {
    const page = mount(ChatPage, { props })
    await layOut(page, 50)
    await page.get('.chat-page__turns').trigger('scroll')
    await page.get('.chat-page__turns').trigger('scroll')
    expect(page.emitted('earlier')).toHaveLength(1)
    expect(page.emitted('later')).toBeUndefined()
  })

  it('asks for the later messages once near the bottom', async () => {
    const page = mount(ChatPage, { props })
    await layOut(page, 1550)
    await page.get('.chat-page__turns').trigger('scroll')
    expect(page.emitted('later')).toHaveLength(1)
    expect(page.emitted('earlier')).toBeUndefined()
  })

  it('asks for nothing in the middle, or when there is no more', async () => {
    const page = mount(ChatPage, { props })
    const turns = await layOut(page, 800)
    await page.get('.chat-page__turns').trigger('scroll')
    await page.setProps({ hasEarlier: false })
    turns.scrollTop = 0
    await page.get('.chat-page__turns').trigger('scroll')
    expect(page.emitted('earlier')).toBeUndefined()
    expect(page.emitted('later')).toBeUndefined()
  })
})
