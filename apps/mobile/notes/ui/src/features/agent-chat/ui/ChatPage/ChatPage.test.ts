import { describe, expect, it } from 'vitest'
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
  it('shows the title and the turns, and opens the note a turn changed', async () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [] } })
    expect(page.get('.chat-page__title').text()).toBe('Peas')
    expect(page.get('.message-bubble').text()).toBe('Add peas')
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

  it('names the model the agent answers with on the title, and a tap on it asks to choose another', async () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [], modelTitle: 'Heron' } })
    const title = page.get('button[aria-label="Peas, Model: Heron"]')
    await title.trigger('click')
    expect(page.emitted('choose-model')).toHaveLength(1)
  })

  it('names the title alone while the model is not known', () => {
    const page = mount(ChatPage, { props: { chat: CHAT, files: [] } })
    expect(page.get('.chat-page__title').attributes('aria-label')).toBe('Peas, Model')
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
})
