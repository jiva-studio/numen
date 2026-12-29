/** What a message to the agent waits for and carries, and where it goes back, with an agent that answers at once. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { asFailure, asValue } from '@numen/result'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import type { Agent, AgentScreenContext } from '@/features/agent-chat'
import { agent, createStoryPhone } from '@/testing/home'
import { useAgentTalk } from './useAgentTalk'
import { useNavigationStack } from './useNavigationStack'

const NOTE: AgentScreenContext = { kind: 'note', notePath: 'Seeds.md' }
const IDENTITY: PhoneIdentity = {
  accountFingerprint: '3F2A 91C0',
  deviceFingerprint: '1234',
  isBackedUp: true,
}

const mounted: VueWrapper[] = []

interface TalkOptions {
  readonly hasIdentity?: boolean
  readonly listModels?: Agent['listModels']
}

async function openTalk(options: TalkOptions = {}) {
  const { stack } = useNavigationStack()
  const message = ref('')
  const errors: string[] = []
  const phone: { identity: PhoneIdentity | undefined; screen: AgentScreenContext | undefined } = {
    identity: options.hasIdentity === false ? undefined : IDENTITY,
    screen: NOTE,
  }
  const ask = vi.fn(agent.ask)
  const listModels = vi.fn(options.listModels ?? agent.listModels)
  const saveNote = vi.fn(() => Promise.resolve(true))
  const leaveNote = vi.fn(() => Promise.resolve(true))
  const getIdentity = vi.fn<IdentityApi['getIdentity']>(() =>
    Promise.resolve(asValue(phone.identity)),
  )
  let talk!: ReturnType<typeof useAgentTalk>
  mounted.push(
    mount(
      defineComponent({
        setup() {
          talk = useAgentTalk({
            agent: { ...agent, ask, listModels },
            timer: { start: () => 0, stop: () => undefined },
            onError: (reason) => errors.push(reason),
            openFile: () => undefined,
            onChatsChanged: () => undefined,
            vaultId: 'garden',
            identity: { ...createStoryPhone().identity, getIdentity },
            stack,
            message,
            getScreen: () => phone.screen,
            saveNote,
            leaveNote,
          })
          return () => h('div')
        },
      }),
    ),
  )
  await flushPromises()
  const send = async (text: string): Promise<void> => {
    talk.send(text)
    await flushPromises()
  }
  const getQuestions = () => ask.mock.calls.map(([question]) => question)
  return {
    talk,
    stack,
    message,
    errors,
    phone,
    listModels,
    saveNote,
    leaveNote,
    getIdentity,
    send,
    getQuestions,
  }
}

afterEach(() => {
  for (const one of mounted.splice(0)) one.unmount()
})

describe('a message to the agent', () => {
  it('carries the screen of the moment it was sent, though another opens before the request starts', async () => {
    const { talk, phone, getIdentity, getQuestions } = await openTalk()
    let finishIdentity = (): void => undefined
    getIdentity.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishIdentity = () => resolve(asValue(IDENTITY))
        }),
    )

    talk.send('Add a list of tools here')
    await flushPromises()
    phone.screen = { kind: 'plex', notePath: 'Home.md' }
    expect(getQuestions()).toEqual([])
    finishIdentity()
    await flushPromises()

    expect(getQuestions()).toMatchObject([{ text: 'Add a list of tools here', screen: NOTE }])
  })

  it('starts a chat over the views and goes to the chat open on the page', async () => {
    const { stack, send, getQuestions } = await openTalk()
    await send('When do peas go out?')
    const chatId = getQuestions()[0]?.chatId ?? ''
    stack.push({ kind: 'chat', id: chatId })
    await flushPromises()

    await send('And beans?')
    stack.pop()
    await send('And kale?')

    const ids = getQuestions().map((question) => question.chatId)
    expect(ids[1]).toBe(chatId)
    expect(ids[2]).not.toBe(chatId)
  })

  it('goes back to the bar, and asks nothing, when the edits of the open note cannot be saved', async () => {
    const { message, saveNote, send, getQuestions } = await openTalk()
    saveNote.mockResolvedValueOnce(false)

    await send('Add a list of tools here')

    expect(message.value).toBe('Add a list of tools here')
    expect(getQuestions()).toEqual([])
  })

  it('goes back to the bar before what was typed since, with the reason, when no model can answer', async () => {
    const { message, errors, send, getQuestions } = await openTalk({
      listModels: () => Promise.resolve(asFailure('No network')),
    })
    message.value = 'And the beans?'

    await send('Water the peas')

    expect(message.value).toBe('Water the peas\nAnd the beans?')
    expect(errors).toEqual(['No network'])
    expect(getQuestions()).toEqual([])
  })
})

describe('a message on a phone without an identity', () => {
  it('goes back to the bar, asks nothing and opens Numen Sync', async () => {
    const { stack, message, send, getQuestions } = await openTalk({ hasIdentity: false })

    await send('Water the beans')

    expect(message.value).toBe('Water the beans')
    expect(stack.top.value).toEqual({ kind: 'sync', page: 'root' })
    expect(getQuestions()).toEqual([])
  })

  it('opens nothing over a note that cannot be left', async () => {
    const { stack, message, leaveNote, send } = await openTalk({ hasIdentity: false })
    leaveNote.mockResolvedValueOnce(false)

    await send('Water the beans')

    expect(message.value).toBe('Water the beans')
    expect(stack.top.value).toBeNull()
  })
})

describe('the models of the agent', () => {
  it('are listed at the start on a phone with an identity', async () => {
    const { listModels } = await openTalk()

    expect(listModels).toHaveBeenCalledOnce()
  })

  it('are listed once the identity is made in Numen Sync', async () => {
    const { listModels, phone, stack } = await openTalk({ hasIdentity: false })
    stack.push({ kind: 'sync', page: 'root' })
    await flushPromises()
    expect(listModels).not.toHaveBeenCalled()

    phone.identity = IDENTITY
    stack.pop()
    await flushPromises()

    expect(listModels).toHaveBeenCalledOnce()
  })
})
