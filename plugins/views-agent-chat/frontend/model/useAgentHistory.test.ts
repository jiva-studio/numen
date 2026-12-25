import { asFailure, asValue } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { effectScope, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import type { Conversation } from '../thread'
import { useAgentHistory } from './useAgentHistory'
import { importSavedChat } from './importSavedChat'

const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
const date = '2026-01-01T00:00:00Z'
const page: chathistory.MessagePage = {
  chat: {
    chatId,
    title: 'Wolves',
    sourceRevision: 2,
    createdAt: date,
    lastMessageAt: date,
    lastModifiedAt: date,
  },
  revision: 9,
  hasEarlier: false,
  hasLater: false,
  messages: [
    {
      messageId: 'reply',
      parentId: 'question',
      runId: 'run',
      sequence: 1,
      role: 'assistant',
      isInterrupted: false,
      status: 'failed',
      text: 'Partial text',
      error: 'Disconnected',
      agent: '',
      model: '',
    },
  ],
}

function createHistory() {
  const scope = effectScope()
  const pending = ref(false)
  const conversation: Conversation = {
    turns: ref([]),
    isAnswerPending: pending,
    ask: async () => undefined,
    getSourcePath: () => null,
    stop: () => undefined,
  }
  const api: chathistory.ChatHistoryApi = {
    listChats: async () => asValue({ chats: [], revision: 1, nextCursor: '' }),
    getMessages: vi.fn(async () => asValue(page)),
    turns: {
      beginTurn: vi.fn(async (start: chathistory.TurnStart) =>
        asValue({ ...start, isStarted: true, revision: 3 }),
      ),
      finishTurn: vi.fn(async () => asValue(undefined)),
    },
    renameChat: async () => asValue(undefined),
    deleteChat: async () => asValue(undefined),
    async *watchChanges(_, signal) {
      await new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve()))
    },
  }
  const history = scope.run(() =>
    useAgentHistory(
      {
        api,
        chatId,
        search: async () => asValue([]),
        open: async () => undefined,
        start: async () => undefined,
        close: () => undefined,
      },
      conversation,
      null,
    ),
  )!
  return { history, api, conversation, pending, stop: () => scope.stop() }
}

describe('archived agent tabs', () => {
  it('restores the partial reply and continues from its answer ID', async () => {
    const { history, api, conversation, stop } = createHistory()
    await history.session.restore(
      { question: '', model: null, turns: [], chatId, isArchived: true },
      'tab',
    )
    expect(conversation.turns.value[0]).toMatchObject({
      id: 'reply',
      text: 'Partial text',
      state: 'failed',
    })
    expect(history.title.value).toBe('Wolves')
    const result = await history.session.reserve('Continue')
    expect(result.ok).toBe(true)
    expect(api.turns.beginTurn).toHaveBeenCalledWith(
      expect.objectContaining({ chatId, parentId: 'reply', text: 'Continue' }),
    )
    stop()
  })

  it('stores all fragments in one final write and verifies a lost acknowledgement', async () => {
    const { history, api, stop } = createHistory()
    const reserved = await history.session.reserve('Question')
    if (!reserved.ok) throw new Error(reserved.error.message)
    const run = reserved.value
    if (!run) throw new Error('the question was not reserved')
    run.append('First ')
    run.append('part')
    expect(api.turns.finishTurn).not.toHaveBeenCalled()
    const error = asFailure({ code: 'unavailable', message: 'Disconnected' })
    vi.mocked(api.turns.finishTurn).mockResolvedValueOnce(error).mockResolvedValueOnce(error)
    vi.mocked(api.getMessages).mockResolvedValueOnce(
      asValue({
        ...page,
        messages: [
          {
            ...page.messages[0]!,
            runId: run.runId,
            messageId: run.answerId,
            text: 'First part',
          },
        ],
      }),
    )
    expect(await run.finish('failed', 'Disconnected')).toEqual(asValue(undefined))
    expect(api.turns.finishTurn).toHaveBeenCalledTimes(2)
    expect(api.turns.finishTurn).toHaveBeenCalledWith({
      chatId,
      runId: run.runId,
      sequence: 1,
      text: 'First part',
      status: 'failed',
      error: 'Disconnected',
    })
    stop()
  })

  it('retains three pages and restores the tail before continuing from an old message', async () => {
    const { history, api, conversation, pending, stop } = createHistory()
    const getPage = (start: number) => ({
      ...page,
      messages: Array.from({ length: 20 }, (_, index) => ({
        ...page.messages[0]!,
        messageId: String(start + index),
      })),
      hasEarlier: start > 0,
      hasLater: start < 60,
    })
    const read = vi.mocked(api.getMessages)
    for (const start of [60, 40, 20, 0, 60]) read.mockResolvedValueOnce(asValue(getPage(start)))
    await history.session.restore(
      { question: '', model: null, turns: [], chatId, isArchived: true },
      'tab',
    )
    for (let i = 0; i < 3; i++) await history.pagination.loadEarlier()
    expect(conversation.turns.value).toHaveLength(60)
    expect(conversation.turns.value.at(-1)?.id).toBe('59')
    expect(history.pagination.canLoadLater.value).toBe(true)
    pending.value = true
    await history.session.reserve('Continue')
    expect(conversation.turns.value.at(-1)?.id).toBe('79')
    expect(api.turns.beginTurn).toHaveBeenCalledWith(expect.objectContaining({ parentId: '79' }))
    stop()
  })

  it('opens the last selected message after the live reply settles', async () => {
    const { history, conversation, pending, stop } = createHistory()
    pending.value = true
    conversation.turns.value = [{ id: 'live', voice: 'response', text: 'Streaming' }]
    history.session.show({ page, focus: { messageId: 'reply' } })
    const earlier = {
      ...page,
      hasLater: true,
      messages: [{ ...page.messages[0]!, messageId: 'earlier' }],
    }
    history.session.show({ page: earlier, focus: { messageId: 'earlier' } })
    expect(conversation.turns.value[0]?.id).toBe('live')
    pending.value = false
    await nextTick()
    expect(conversation.turns.value[0]?.id).toBe('earlier')
    expect(history.focus.value?.messageId).toBe('earlier')
    expect(history.pagination.canLoadLater.value).toBe(true)
    stop()
  })

  it('leaves a denied archive unavailable for dispatch', async () => {
    const { history, api, stop } = createHistory()
    vi.mocked(api.getMessages).mockResolvedValueOnce(
      asFailure({ code: 'permission_denied', message: 'Denied' }),
    )
    await history.session.restore(
      { question: '', model: null, turns: [], chatId, isArchived: true },
      'tab',
    )
    expect(history.error.value?.code).toBe('permission_denied')
    expect((await history.session.reserve('Continue')).ok).toBe(false)
    expect(api.turns.beginTurn).not.toHaveBeenCalled()
    stop()
  })

  it('resumes an interrupted import without finishing a preceding answer again', async () => {
    const { api, stop } = createHistory()
    const saved = {
      question: '',
      model: null,
      turns: [
        { id: 'a', voice: 'prompt' as const, text: 'First' },
        { id: 'b', voice: 'response' as const, text: 'Answer' },
        { id: 'c', voice: 'prompt' as const, text: 'Second' },
      ],
    }
    const finish = vi.mocked(api.turns.finishTurn)
    finish.mockResolvedValueOnce(asValue(undefined))
    finish.mockResolvedValueOnce(asFailure({ code: 'unavailable', message: 'Disconnected' }))
    expect((await importSavedChat(api, chatId, saved)).ok).toBe(false)
    const [first, second] = vi.mocked(api.turns.beginTurn).mock.calls.map(([start]) => start)
    vi.mocked(api.turns.beginTurn).mockImplementation(async (start) =>
      asValue({ ...start, isStarted: false, revision: 3 }),
    )
    const read = vi.mocked(api.getMessages)
    read.mockResolvedValueOnce(
      asValue({
        ...page,
        messages: [
          {
            ...page.messages[0]!,
            messageId: first!.answerId,
            runId: first!.runId,
            text: 'Answer',
            status: 'completed',
            error: '',
          },
        ],
      }),
    )
    read.mockResolvedValueOnce(
      asValue({
        ...page,
        messages: [
          {
            ...page.messages[0]!,
            messageId: second!.answerId,
            runId: second!.runId,
            text: '',
            status: 'pending',
            error: '',
            sequence: 0,
          },
        ],
      }),
    )
    finish.mockClear()
    expect((await importSavedChat(api, chatId, saved)).ok).toBe(true)
    expect(finish).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ runId: second!.runId }),
    )
    stop()
  })

  it('reserves the same legacy IDs on retry without guessing a model', async () => {
    const { api, stop } = createHistory()
    const saved = {
      question: 'draft',
      model: { connectionId: 'chosen', modelId: 'new' },
      turns: [
        { id: 'a', voice: 'prompt' as const, text: 'Question' },
        { id: 'b', voice: 'response' as const, text: 'Reply' },
      ],
    }
    await importSavedChat(api, chatId, saved)
    await importSavedChat(api, chatId, saved)
    const requests = vi.mocked(api.turns.beginTurn).mock.calls
    expect(requests[0]).toEqual(requests[1])
    expect(requests[0]?.[0]).toMatchObject({ agent: '', model: '', text: 'Question' })
    stop()
  })
})
