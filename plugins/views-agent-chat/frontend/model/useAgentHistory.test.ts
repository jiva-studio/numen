import { asFailure, asValue } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { effectScope, nextTick, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { Conversation } from '../thread'
import { t } from '../lib/t'
import { useAgentHistory } from './useAgentHistory'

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
  it('refreshes the tail only for a changed revision of the open chat', async () => {
    const { history, api, pending, stop } = createHistory()
    const read = vi.mocked(api.getMessages)
    const summary = { ...page.chat, title: 'New title', sourceRevision: 3 }
    history.session.show({ page })
    history.catalogue.rows.value = [{ ...summary, chatId: 'other' }]
    await nextTick()
    expect(history.title.value).toBe('Wolves')
    history.catalogue.rows.value = [{ ...summary, sourceRevision: 2 }]
    await nextTick()
    expect(history.title.value).toBe('New title')
    expect(read).not.toHaveBeenCalled()
    pending.value = true
    history.catalogue.rows.value = [summary]
    await nextTick()
    expect(read).not.toHaveBeenCalled()
    read.mockResolvedValueOnce(asValue({ ...page, chat: summary }))
    pending.value = false
    await flushPromises()
    expect(read.mock.calls).toStrictEqual([[{ chatId, limit: 20 }]])
    stop()
  })

  it('keeps an old page and a focused message during catalogue changes', async () => {
    const { history, api, stop } = createHistory()
    const summary = { ...page.chat, title: 'Updated', sourceRevision: 3 }
    history.session.show({ page: { ...page, hasLater: true } })
    history.catalogue.rows.value = [summary]
    await nextTick()
    expect(history.title.value).toBe('Updated')
    expect(api.getMessages).not.toHaveBeenCalled()
    history.session.show({ page, focus: { messageId: 'reply' } })
    history.catalogue.rows.value = [{ ...summary, sourceRevision: 4 }]
    await nextTick()
    expect(history.focus.value?.messageId).toBe('reply')
    expect(api.getMessages).not.toHaveBeenCalled()
    stop()
  })

  it('refreshes a deferred pending reply after the live answer settles', async () => {
    const { history, api, conversation, pending, stop } = createHistory()
    const answer = page.messages[0]!
    pending.value = true
    history.session.show({
      page: {
        ...page,
        messages: [
          { ...answer, messageId: 'question', role: 'user', status: 'completed' },
          { ...answer, status: 'pending', text: '', error: '' },
        ],
      },
      focus: { messageId: 'reply' },
    })
    await nextTick()
    expect(api.getMessages).not.toHaveBeenCalled()
    pending.value = false
    await flushPromises()
    expect(api.getMessages).toHaveBeenCalledWith({ chatId, messageId: 'reply', limit: 20 })
    expect(conversation.turns.value[0]?.text).toBe('Partial text')
    expect(history.focus.value?.messageId).toBe('reply')
    stop()
  })

  it('rejects foreign openings and ignores openings after disposal', () => {
    const { history, conversation, stop } = createHistory()
    expect(history.title.value).toBe('')
    expect(history.pagination.canLoadEarlier.value).toBe(false)
    expect(history.pagination.canLoadLater.value).toBe(false)
    history.session.show({ page: { ...page, chat: { ...page.chat, chatId: 'other' } } })
    expect(conversation.turns.value).toStrictEqual([])
    stop()
    history.session.show({ page })
    expect(conversation.turns.value).toStrictEqual([])
  })

  it('blocks concurrent paging and keeps a failed page request visible', async () => {
    const { history, api, pending, stop } = createHistory()
    const read = vi.mocked(api.getMessages)
    await history.pagination.loadEarlier()
    expect(read).not.toHaveBeenCalled()
    history.session.show({ page: { ...page, hasEarlier: true, hasLater: true } })
    pending.value = true
    await history.pagination.loadLater()
    expect(read).not.toHaveBeenCalled()
    pending.value = false
    read.mockResolvedValueOnce(asFailure({ code: 'permission_denied', message: 'Denied' }))
    const loading = history.pagination.loadEarlier()
    await history.pagination.loadLater()
    await loading
    expect(read).toHaveBeenCalledTimes(1)
    expect(history.error.value?.message).toBe('Denied')
    expect(history.pagination.canLoadLater.value).toBe(true)
    stop()
  })

  it('marks unanswered questions and keeps partial replies and errors separate', () => {
    const { history, conversation, stop } = createHistory()
    const reply = page.messages[0]!
    const question = { ...reply, role: 'user' as const, status: 'completed' as const, error: '' }
    history.session.show({
      page: {
        ...page,
        messages: [
          { ...question, messageId: 'one', text: 'First' },
          { ...reply, parentId: 'one', status: 'completed', text: 'Answer', error: '' },
          { ...question, messageId: 'two', text: 'Second' },
          { ...reply, parentId: 'two', messageId: 'partial' },
          { ...reply, messageId: 'error', text: '' },
          {
            ...reply,
            messageId: 'interrupted',
            status: 'pending',
            isInterrupted: true,
            text: '',
            error: '',
          },
          { ...reply, messageId: 'stopped', status: 'interrupted', text: '', error: '' },
        ],
      },
    })
    expect(conversation.turns.value).toStrictEqual([
      { id: 'one', voice: 'prompt', state: 'settled', text: 'First' },
      { id: 'reply', voice: 'response', state: 'settled', text: 'Answer' },
      { id: 'two', voice: 'prompt', state: 'settled', text: 'Second', isUnanswered: true },
      {
        id: 'partial',
        voice: 'response',
        state: 'failed',
        text: 'Partial text',
        aside: 'Disconnected',
      },
      { id: 'error', voice: 'response', state: 'failed', text: 'Disconnected' },
      { id: 'interrupted', voice: 'response', state: 'failed', text: t('chat.stopped') },
      { id: 'stopped', voice: 'response', state: 'failed', text: t('chat.stopped') },
    ])
    stop()
  })

  it('loads later messages from the last ID and drops focus with the oldest page', async () => {
    const { history, api, conversation, stop } = createHistory()
    const getPage = (id: number) => ({
      ...page,
      messages: [{ ...page.messages[0]!, messageId: String(id) }],
      hasEarlier: id > 1,
      hasLater: id < 4,
    })
    history.session.show({ page: getPage(1), focus: { messageId: '1' } })
    const read = vi.mocked(api.getMessages)
    for (const id of [2, 3, 4]) read.mockResolvedValueOnce(asValue(getPage(id)))
    await history.pagination.loadEarlier()
    await history.pagination.loadLater()
    await history.pagination.loadLater()
    expect(history.focus.value?.messageId).toBe('1')
    expect(history.pagination.canLoadEarlier.value).toBe(false)
    await history.pagination.loadLater()
    await history.pagination.loadLater()
    expect(read.mock.calls).toStrictEqual([
      [{ chatId, afterId: '1', limit: 20 }],
      [{ chatId, afterId: '2', limit: 20 }],
      [{ chatId, afterId: '3', limit: 20 }],
    ])
    expect(conversation.turns.value.map(({ id }) => id)).toStrictEqual(['2', '3', '4'])
    expect(history.focus.value).toBeUndefined()
    expect(history.pagination.canLoadEarlier.value).toBe(true)
    expect(history.pagination.canLoadLater.value).toBe(false)
    stop()
  })

  it('ignores overlapping pages and reloads the tail after a revision change', async () => {
    const { history, api, conversation, stop } = createHistory()
    const opening = { ...page, hasEarlier: true }
    history.session.show({ page: opening })
    const read = vi.mocked(api.getMessages)
    const tail = { ...page, chat: { ...page.chat, sourceRevision: 3, title: 'Bears' } }
    read
      .mockResolvedValueOnce(asValue(opening))
      .mockResolvedValueOnce(asValue(tail))
      .mockResolvedValueOnce(asValue(tail))
    await history.pagination.loadEarlier()
    expect(conversation.turns.value.map(({ id }) => id)).toStrictEqual(['reply'])
    await history.pagination.loadEarlier()
    expect(read.mock.calls).toStrictEqual([
      [{ chatId, beforeId: 'reply', limit: 20 }],
      [{ chatId, beforeId: 'reply', limit: 20 }],
      [{ chatId, limit: 20 }],
    ])
    expect(history.title.value).toBe('Bears')
    expect(history.pagination.canLoadEarlier.value).toBe(false)
    stop()
  })

  it('ignores a late response after another opening or tab disposal', async () => {
    const { history, api, conversation, stop } = createHistory()
    const read = vi.mocked(api.getMessages)
    history.session.show({ page: { ...page, hasEarlier: true } })
    const earlier = history.pagination.loadEarlier()
    history.session.show({
      page: { ...page, chat: { ...page.chat, title: 'Bears' }, hasEarlier: true },
    })
    await earlier
    expect(history.title.value).toBe('Bears')
    const last = history.pagination.loadEarlier()
    stop()
    await last
    expect(read).toHaveBeenCalledTimes(2)
    expect(history.title.value).toBe('Bears')
    expect(conversation.turns.value.map(({ id }) => id)).toStrictEqual(['reply'])
  })

  it('restores the partial reply and continues from its answer ID', async () => {
    const { history, api, conversation, stop } = createHistory()
    await history.session.restore({ question: '', model: null, chatId, isArchived: true })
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
    await history.session.restore({ question: '', model: null, chatId, isArchived: true })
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
    await history.session.restore({ question: '', model: null, chatId, isArchived: true })
    expect(history.error.value?.code).toBe('permission_denied')
    expect((await history.session.reserve('Continue')).ok).toBe(false)
    expect(api.turns.beginTurn).not.toHaveBeenCalled()
    stop()
  })

  it('opens a new dialogue for a saved tab while no plugin keeps the history', async () => {
    const { history, api, conversation, stop } = createHistory()
    const refused = asFailure({ code: 'not_served', message: 'HTTP 404' })
    vi.mocked(api.getMessages).mockResolvedValue(refused)
    vi.mocked(api.turns.beginTurn).mockResolvedValue(refused)

    await history.session.restore({ question: '', model: null, chatId, isArchived: true })

    expect(conversation.turns.value).toStrictEqual([])
    expect(history.error.value).toBeUndefined()
    expect(history.session.isArchived.value).toBe(false)
    expect(await history.session.reserve('Question')).toStrictEqual(asValue(undefined))
    stop()
  })
})
