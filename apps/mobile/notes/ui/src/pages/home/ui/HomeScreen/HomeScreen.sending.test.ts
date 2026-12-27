/**
 * Messages sent in a saved chat on the home screen, and what the chat shows once it is opened again, over an archive
 * of chats and a history of the vault held in memory.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asFailure, asValue } from '@numen/result'
import { FloatingBar } from '@numen/mobile-ui'
import type { Agent } from '@/features/agent-chat'
import { createAgentApi } from '@/features/agent-chat'
import { createAgentClients } from '@/shared/api/clients'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createRunHistory } from '@/shared/testing/runHistory'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'

const NO_TIMER = { start: () => 0, stop: () => undefined }
const NO_KEYBOARD = { getInset: () => 0, watch: () => () => undefined }
const QUESTION = 'Plan for the spring garden'
const RUN = 'run-garden'

async function createArchive(isAnswered: boolean) {
  const archive = chathistorytest.createMemoryArchive()
  await archive.turns.beginTurn({
    chatId: 'garden',
    runId: RUN,
    questionId: 'question',
    answerId: 'answer',
    parentId: '',
    text: QUESTION,
    agent: 'numen',
    model: 'numen',
  })
  if (isAnswered)
    await archive.turns.finishTurn({
      chatId: 'garden',
      runId: RUN,
      sequence: 1,
      text: 'Added the seeds',
      status: 'completed',
    })
  return archive
}

async function openChat(archive: chathistorytest.MemoryArchive, chatAgent: Agent) {
  const phone = createStoryPhone()
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: phone.getVault(),
      notes: phone.notes,
      files: phone.files,
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
      },
      identity: phone.identity,
      watchVault: phone.watch,
      agent: { ...chatAgent, createChatHistory: () => archive },
      plugins: NO_PLUGINS,
      device: { timer: NO_TIMER, keyboard: NO_KEYBOARD, storage: createMemoryStorage() },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  await home.get('button[aria-label="Chats"]').trigger('click')
  await home.get('.chats-view__row').trigger('click')
  await flushPromises()
  const send = async (text: string): Promise<void> => {
    home.getComponent(FloatingBar).vm.$emit('send', text)
    await flushPromises()
  }
  const readField = () => home.emitted<[string]>('update:message')?.at(-1)?.[0]
  return { home, send, readField }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('a message sent in a chat', () => {
  it('stays in the field while the answer of the chat is running', async () => {
    const archive = await createArchive(true)
    const asked: string[] = []
    const chat = await openChat(archive, {
      ...agent,
      ask: (question) => {
        asked.push(question.text)
        return new Promise(() => undefined)
      },
    })

    await chat.send('First')
    await chat.send('Second')

    expect(asked).toEqual(['First'])
    expect(chat.readField()).toBe('Second')
    expect(document.querySelector('[data-testid="error"]')?.textContent ?? '').not.toContain(
      'chat has changed',
    )
  })

  it.each<[string, string, Agent['listModels']]>([
    ['the models cannot be listed', 'No network', () => Promise.resolve(asFailure('No network'))],
    ['there is no model', 'No models available', () => Promise.resolve(asValue([]))],
  ])('goes back to the field with the reason in a toast when %s', async (_, reason, listModels) => {
    const chat = await openChat(await createArchive(true), { ...agent, listModels })

    await chat.send('Water the beans')

    expect(chat.readField()).toBe('Water the beans')
    expect(document.querySelector('[data-testid="error"]')?.textContent).toContain(reason)
  })

  it('goes back to the field when the history cannot be written', async () => {
    const archive = await createArchive(true)
    const chat = await openChat(
      {
        ...archive,
        turns: {
          ...archive.turns,
          beginTurn: () =>
            Promise.resolve(asFailure({ code: 'unavailable', message: 'The disk is full' })),
        },
      },
      agent,
    )

    await chat.send('Water the beans')

    expect(chat.readField()).toBe('Water the beans')
    expect(document.body.textContent).toContain('The disk is full')
  })
})

describe('a saved answer that changed notes', () => {
  async function openAnsweredChat() {
    const history = createRunHistory('notebook')
    const archive = await createArchive(true)
    history.add(RUN, [{ kind: 'write', path: 'Seeds.md' }])
    const undos: string[] = []
    const transport = createCoreTransport({
      history: {
        listChanges: history.listChanges,
        undoChangeSet: (request) => {
          undos.push(request.changeSet)
          return { undone: ['Seeds.md'] }
        },
      },
    })
    const core = createAgentApi(createAgentClients(transport), () => Promise.resolve(undefined))
    const chat = await openChat(archive, { ...core, listModels: agent.listModels })
    const findUndo = () => chat.home.findAll('button').find((one) => one.text() === 'Undo')
    return { ...chat, undos, findUndo }
  }

  it('lists the notes of its run and undoes that run', async () => {
    const chat = await openAnsweredChat()

    expect(chat.home.get('.chat-page').text()).toContain('Seeds')
    await chat.findUndo()?.trigger('click')
    await flushPromises()

    expect(chat.undos).toEqual([RUN])
    expect(chat.home.get('.chat-page').text()).toContain('Undone: Seeds')
  })
})
