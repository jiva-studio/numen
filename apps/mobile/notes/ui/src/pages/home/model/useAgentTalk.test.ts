/** What a message to the agent waits for and carries, and where it goes back, with an agent that answers at once. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { acp } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asFailure, asValue } from '@numen/result'
import { getNow } from '@numen/ui'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import type { Agent, AgentScreenContext } from '@/features/agent-chat'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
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
  readonly ask?: Agent['ask']
  readonly archive?: chathistorytest.MemoryArchive
  readonly storage?: ReturnType<typeof createMemoryStorage>
  readonly vaultId?: string
}

async function openTalk(options: TalkOptions = {}) {
  const { stack } = useNavigationStack()
  const message = ref('')
  const errors: string[] = []
  const phone: { identity: PhoneIdentity | undefined; screen: AgentScreenContext | undefined } = {
    identity: options.hasIdentity === false ? undefined : IDENTITY,
    screen: NOTE,
  }
  const ask = vi.fn(options.ask ?? agent.ask)
  const archive = options.archive ?? chathistorytest.createMemoryArchive(getNow)
  const listChats = vi.fn(archive.listChats)
  const onChatsChanged = vi.fn()
  const storage = options.storage ?? createMemoryStorage()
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
            agent: {
              ...agent,
              ask,
              listModels,
              createChatHistory: () => ({ ...archive, listChats }),
            },
            timer: { start: () => 0, stop: () => undefined },
            storage,
            onError: (reason) => errors.push(reason),
            openFile: () => undefined,
            onChatsChanged,
            vaultId: options.vaultId ?? 'garden',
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
    archive,
    storage,
    stack,
    message,
    errors,
    phone,
    listChats,
    onChatsChanged,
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

const NOTE_PAGE = { kind: 'note', path: 'Seeds.md' } as const
const MINUTE = 60_000

const answerInWords: Agent['ask'] = ({ text }) => Promise.resolve(asValue({ text: `Re: ${text}` }))

function createHeldAgent() {
  const finishes: (() => void)[] = []
  const ask: Agent['ask'] = async (question, show) => {
    await new Promise<void>((resolve) => finishes.push(resolve))
    return answerInWords(question, show)
  }
  return {
    ask,
    finish: async () => {
      finishes.shift()?.()
      await flushPromises()
    },
  }
}

function createHeldArchive() {
  const archive = chathistorytest.createMemoryArchive(getNow)
  let hold: Promise<void> | undefined
  return {
    archive: {
      ...archive,
      getMessages: async (query: Parameters<typeof archive.getMessages>[0]) => {
        await hold
        return archive.getMessages(query)
      },
    },
    /** Holds the reads that start while `run` runs, and returns what lets them end. */
    holdReads: async (run: () => Promise<void>) => {
      let release: () => void = () => undefined
      hold = new Promise<void>((resolve) => (release = resolve))
      await run()
      hold = undefined
      return async () => {
        release()
        await flushPromises()
      }
    },
  }
}

const openWords = (options: TalkOptions = {}) => openTalk({ ask: answerInWords, ...options })

type Talk = Awaited<ReturnType<typeof openTalk>>

const listChatIds = ({ getQuestions }: Talk) => getQuestions().map((question) => question.chatId)

const listEarlier = ({ getQuestions }: Talk) =>
  getQuestions().map((question) =>
    (question.earlier ?? []).map(
      ({ role, text }) => `${role === acp.HistoryRole.PERSON ? 'person' : 'agent'}: ${text}`,
    ),
  )

async function addTurn(archive: chathistorytest.MemoryArchive, chatId: string, text: string) {
  const runId = crypto.randomUUID()
  await archive.turns.beginTurn({
    chatId,
    runId,
    questionId: crypto.randomUUID(),
    answerId: crypto.randomUUID(),
    parentId: archive.chats.get(chatId)?.at(-1)?.messageId ?? '',
    text,
    agent: 'numen-agent',
    model: 'example/heron',
  })
  await archive.turns.finishTurn({
    chatId,
    runId,
    sequence: 1,
    text: `Re: ${text}`,
    status: 'completed',
  })
  await flushPromises()
}

describe('a message sent outside a chat page', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'], now: Date.parse('2026-03-01T09:00:00Z') })
  })
  afterEach(() => {
    vi.useRealTimers()
  })
  const wait = (time: number) => vi.setSystemTime(getNow() + time)

  it('continues the chat of the message sent on its page before', async () => {
    const opened = await openWords()
    opened.stack.push(NOTE_PAGE)
    opened.talk.newChat()
    await flushPromises()
    expect(opened.stack.top.value?.kind).toBe('chat')

    await opened.send('Plan the beds')
    opened.stack.pop()
    await flushPromises()
    await opened.send('Yes, add it')
    await opened.send('And the beans')

    expect(new Set(listChatIds(opened)).size).toBe(1)
    expect(listEarlier(opened)).toEqual([
      [],
      ['person: Plan the beds', 'agent: Re: Plan the beds'],
      [
        'person: Plan the beds',
        'agent: Re: Plan the beds',
        'person: Yes, add it',
        'agent: Re: Yes, add it',
      ],
    ])
    expect(opened.getQuestions().at(-1)?.screen).toEqual(NOTE)
  })

  it('shows its answer in the card, and the card opens the whole chat', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    await opened.send('Yes, add it')

    const { card } = opened.talk.talk
    expect(card.value).toMatchObject({
      previous: [
        { isMine: false, text: 'Re: Plan the beds' },
        { isMine: true, text: 'Yes, add it' },
      ],
      text: 'Re: Yes, add it',
      isRunning: false,
    })
    opened.talk.openChat(card.value?.chatId ?? '')
    await flushPromises()

    expect(opened.talk.talk.chats.value[0]?.turns.map((turn) => turn.text)).toEqual([
      'Plan the beds',
      'Re: Plan the beds',
      'Yes, add it',
      'Re: Yes, add it',
    ])
  })

  it('goes to the chat open on the page, whatever its age, which is then the last one', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    opened.talk.newChat()
    await flushPromises()
    await opened.send('Order peas')
    opened.stack.pop()
    wait(120 * MINUTE)
    const [first = ''] = listChatIds(opened)
    opened.talk.openChat(first)
    await flushPromises()

    await opened.send('And in April?')
    opened.stack.pop()
    await opened.send('Yes, add it')

    expect(listChatIds(opened).slice(2)).toEqual([first, first])
  })

  it('starts a chat after the new chat action', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    opened.talk.newChat()
    await flushPromises()
    opened.stack.pop()

    await opened.send('Order peas')

    const [first, second] = listChatIds(opened)
    expect(second).not.toBe(first)
    expect(listEarlier(opened)[1]).toEqual([])
  })

  it('continues the chat after its card is closed or its page is opened', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    opened.talk.talk.dismiss()
    await opened.send('Yes, add it')
    expect(opened.talk.talk.card.value).toMatchObject({ previous: [], text: 'Re: Yes, add it' })
    opened.talk.openChat(listChatIds(opened)[0] ?? '')
    await flushPromises()
    opened.stack.pop()
    await opened.send('And the beans')

    expect(new Set(listChatIds(opened)).size).toBe(1)
  })

  it.each([
    ['here', (opened: Talk, id: string) => opened.talk.talk.archive.catalogue.deleteChat(id)],
    ['on another device', (opened: Talk, id: string) => opened.archive.deleteChat(id)],
  ])('starts a chat when the last one was deleted %s', async (_, remove) => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    const [first = ''] = listChatIds(opened)
    await remove(opened, first)
    await flushPromises()

    await opened.send('Order peas')

    expect(listChatIds(opened)[1]).not.toBe(first)
    expect(opened.archive.chats.has(first)).toBe(false)
    expect(opened.talk.talk.card.value).toMatchObject({ previous: [], text: 'Re: Order peas' })
    expect(opened.errors).toEqual([])
  })

  it('leaves a newer chat of another device alone', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    wait(MINUTE)
    await addTurn(opened.archive, 'elsewhere', 'Order peas')

    await opened.send('Yes, add it')

    const [first, second] = listChatIds(opened)
    expect(second).toBe(first)
  })

  it('follows the messages another device added to the chat', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    await addTurn(opened.archive, listChatIds(opened)[0] ?? '', 'And the paths?')

    await opened.send('Yes, add it')

    expect(opened.errors).toEqual([])
    expect(listEarlier(opened)[1]?.at(-1)).toBe('agent: Re: And the paths?')
  })

  it('follows the last message while an older page of the chat is loaded', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    const [chatId = ''] = listChatIds(opened)
    for (let index = 0; index < 45; index++) await addTurn(opened.archive, chatId, `q${index}`)
    const { archive } = opened.talk.talk
    await archive.open({ chatId })
    for (let page = 0; page < 3; page++) await archive.loadEarlier()
    expect(archive.opened.value?.hasLater).toBe(true)

    await opened.send('Yes, add it')

    expect(opened.errors).toEqual([])
    expect(listEarlier(opened)[1]?.at(-1)).toBe('agent: Re: q44')
  })

  it('continues the chat after a restart, in the vault it was sent in', async () => {
    const before = await openWords()
    await before.send('Plan the beds')
    const { archive, storage } = before
    const after = await openWords({ archive, storage })
    const other = await openWords({ storage, vaultId: 'notebook' })

    await after.send('Yes, add it')
    await other.send('Order peas')

    const [first] = listChatIds(before)
    expect(listChatIds(after)).toEqual([first])
    expect(listEarlier(after)[0]).toEqual(['person: Plan the beds', 'agent: Re: Plan the beds'])
    expect(listChatIds(other)).not.toEqual([first])
  })

  it.each([
    ['continues the chat 30 minutes after its last message', 30 * MINUTE, true],
    ['starts a chat later than 30 minutes after its last message', 30 * MINUTE + 1, false],
  ])('%s, which is the answer', async (_, time, isContinued) => {
    const held = createHeldAgent()
    const opened = await openTalk({ ask: held.ask })
    await opened.send('Plan the beds')
    wait(10 * MINUTE)
    await held.finish()
    wait(time)

    await opened.send('Yes, add it')

    const [first, second] = listChatIds(opened)
    expect(opened.getQuestions()).toHaveLength(2)
    expect(second === first).toBe(isContinued)
    expect(listEarlier(opened)[1]).toHaveLength(isContinued ? 2 : 0)
    expect(opened.talk.talk.card.value).toMatchObject({
      chatId: second,
      previous: isContinued
        ? [
            { isMine: false, text: 'Re: Plan the beds' },
            { isMine: true, text: 'Yes, add it' },
          ]
        : [],
    })
  })

  it('leaves the chat started while the age of the last one was read', async () => {
    const { archive, holdReads } = createHeldArchive()
    const opened = await openWords({ archive })
    await opened.send('Plan the beds')
    wait(31 * MINUTE)
    const release = await holdReads(() => opened.send('Order peas'))
    opened.talk.newChat()
    await flushPromises()
    const shown = opened.talk.talk.chats.value
    await release()

    expect(opened.getQuestions()).toHaveLength(2)
    expect(opened.talk.talk.chats.value).toEqual(shown)
    expect(opened.talk.talk.card.value).toBeNull()

    opened.stack.pop()
    await opened.send('Buy a hose')
    expect(new Set(listChatIds(opened)).size).toBe(3)
  })

  it('continues the chat written to on its page while the age of the last one was read', async () => {
    const { archive, holdReads } = createHeldArchive()
    const opened = await openWords({ archive })
    await opened.send('Plan the beds')
    wait(31 * MINUTE)
    const release = await holdReads(() => opened.send('Order peas'))
    opened.talk.newChat()
    await flushPromises()
    await opened.send('Buy a hose')
    await release()
    opened.stack.pop()

    await opened.send('A long one')

    const questions = opened.getQuestions()
    const getChatId = (text: string) => questions.find((question) => question.text === text)?.chatId
    expect(questions).toHaveLength(4)
    expect(getChatId('A long one')).toBe(getChatId('Buy a hose'))
    expect(getChatId('Order peas')).not.toBe(getChatId('Buy a hose'))
  })

  it('counts the 30 minutes to the moment it was sent', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    wait(30 * MINUTE)
    opened.saveNote.mockImplementationOnce(() => {
      wait(MINUTE)
      return Promise.resolve(true)
    })

    await opened.send('Yes, add it')

    const [first, second] = listChatIds(opened)
    expect(second).toBe(first)
  })

  it('counts no reading of the chat as a message', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    wait(20 * MINUTE)
    opened.talk.openChat(listChatIds(opened)[0] ?? '')
    await flushPromises()
    opened.stack.pop()
    wait(20 * MINUTE)

    await opened.send('Order peas')

    const [first, second] = listChatIds(opened)
    expect(opened.getQuestions()).toHaveLength(2)
    expect(second).not.toBe(first)
    expect(listEarlier(opened)[1]).toEqual([])
  })

  it('goes back to the bar while the chat is being answered, also after 30 minutes', async () => {
    const held = createHeldAgent()
    const opened = await openTalk({ ask: held.ask })
    await opened.send('Plan the beds')
    wait(40 * MINUTE)

    await opened.send('Yes, add it')

    expect(opened.message.value).toBe('Yes, add it')
    expect(opened.errors).toEqual([])
    expect(opened.getQuestions()).toHaveLength(1)
    expect(opened.talk.talk.card.value?.isRunning).toBe(true)
    await held.finish()
    await opened.send('Yes, add it')
    const [first, second] = listChatIds(opened)
    expect(second).toBe(first)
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

describe('chat catalogue updates on the home screen', () => {
  it('marks a new chat as current while its first catalogue entry is unavailable', async () => {
    const held = createHeldAgent()
    const opened = await openTalk({ ask: held.ask })
    opened.listChats.mockResolvedValueOnce(asValue({ chats: [], revision: 1, nextCursor: '' }))
    await opened.send('Plan the beds')
    expect(opened.talk.talk.chats.value[0]?.when).toBe('Now')
    await held.finish()
  })

  it('notifies search when the revision changes and stays quiet on a reread', async () => {
    const { archive, onChatsChanged, talk } = await openTalk()
    onChatsChanged.mockClear()
    await addTurn(archive, 'other-device', 'Order peas')
    expect(onChatsChanged).toHaveBeenCalled()

    onChatsChanged.mockClear()
    await talk.talk.archive.catalogue.load()
    await flushPromises()
    expect(onChatsChanged).not.toHaveBeenCalled()
  })

  it('shows catalogue errors only on the chat page and clears them after recovery', async () => {
    const { talk, listChats, errors } = await openTalk()
    const { catalogue } = talk.talk.archive
    listChats.mockResolvedValueOnce(asFailure({ code: 'unavailable', message: 'No history' }))
    await catalogue.load()
    await flushPromises()
    expect(errors).toEqual([])

    talk.newChat()
    await flushPromises()
    listChats.mockResolvedValueOnce(asFailure({ code: 'unavailable', message: 'Read failed' }))
    await catalogue.load()
    await flushPromises()
    expect(errors).toEqual(['Read failed'])

    await catalogue.load()
    await flushPromises()
    expect(catalogue.error.value).toBeNull()
    expect(errors).toEqual(['Read failed'])
  })

  it('refreshes the catalogue only when leaving the chat pages', async () => {
    const { talk, stack, listChats } = await openTalk()
    listChats.mockClear()
    stack.push(NOTE_PAGE)
    await flushPromises()
    talk.newChat()
    await flushPromises()
    talk.newChat()
    await flushPromises()
    expect(listChats).not.toHaveBeenCalled()

    stack.pop()
    await flushPromises()
    expect(listChats).not.toHaveBeenCalled()
    stack.pop()
    await flushPromises()
    expect(listChats).toHaveBeenCalledOnce()
    stack.pop()
    await flushPromises()
    expect(listChats).toHaveBeenCalledOnce()
  })
})

describe('chat navigation on the home screen', () => {
  it('reads a chat opened by the stack only when it is absent from the screen', async () => {
    const { archive, stack, talk } = await openTalk()
    await addTurn(archive, 'first', 'Plan the beds')
    await addTurn(archive, 'second', 'Order peas')
    stack.push({ kind: 'chat', id: 'first' })
    await flushPromises()
    expect(talk.talk.chats.value[0]?.id).toBe('first')

    stack.push({ kind: 'chat', id: 'second' })
    await flushPromises()
    expect(talk.talk.chats.value[0]?.id).toBe('second')
    stack.push(NOTE_PAGE)
    await flushPromises()
    stack.pop()
    await flushPromises()
    expect(archive.reads).toEqual([
      { chatId: 'first', limit: 20 },
      { chatId: 'second', limit: 20 },
    ])
  })

  it('loads the requested chat even when a different empty chat is open', async () => {
    const { archive, stack, talk } = await openTalk()
    await addTurn(archive, 'other-device', 'Order peas')
    talk.newChat()
    await flushPromises()
    const chatId = talk.talk.chats.value[0]?.id
    expect(stack.top.value).toMatchObject({
      kind: 'chat',
      id: chatId,
      target: { kind: 'chat', chatId },
    })
    expect(archive.reads).toEqual([])

    talk.openChat('other-device')
    await flushPromises()
    expect(stack.top.value).toMatchObject({
      kind: 'chat',
      id: 'other-device',
      target: { kind: 'chat', chatId: 'other-device' },
    })
    expect(talk.talk.chats.value[0]?.turns.map((turn) => turn.text)).toEqual([
      'Order peas',
      'Re: Order peas',
    ])
  })

  it('keeps a live answer on screen without reading its pending turn from the archive', async () => {
    const held = createHeldAgent()
    const opened = await openTalk({ ask: held.ask })
    await opened.send('Plan the beds')
    const [chatId = ''] = listChatIds(opened)
    opened.archive.reads.length = 0
    opened.talk.openChat(chatId)
    await flushPromises()
    expect(opened.stack.top.value).toMatchObject({ kind: 'chat', id: chatId })
    expect(opened.archive.reads).toEqual([])
    expect(opened.talk.talk.answers.live.value?.chatId).toBe(chatId)
    await held.finish()
  })

  it('refreshes a completed chat when the card opens it', async () => {
    const opened = await openWords()
    await opened.send('Plan the beds')
    const [chatId = ''] = listChatIds(opened)
    await addTurn(opened.archive, chatId, 'Order peas')
    opened.talk.openChat(chatId)
    await flushPromises()
    expect(opened.talk.talk.chats.value[0]?.turns.at(-1)?.text).toBe('Re: Order peas')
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

  it('checks identity again only when leaving Numen Sync', async () => {
    const { stack, getIdentity } = await openTalk({ hasIdentity: false })
    getIdentity.mockClear()
    stack.push(NOTE_PAGE)
    await flushPromises()
    stack.push({ kind: 'sync', page: 'root' })
    await flushPromises()
    stack.push({ kind: 'sync', page: 'identity' })
    await flushPromises()
    expect(getIdentity).not.toHaveBeenCalled()

    stack.pop()
    await flushPromises()
    expect(getIdentity).not.toHaveBeenCalled()
    stack.pop()
    await flushPromises()
    expect(getIdentity).toHaveBeenCalledOnce()
  })
})
