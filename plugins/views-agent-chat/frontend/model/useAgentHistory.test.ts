import { asFailure, asValue } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { effectScope, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import type { Conversation } from '../thread'
import { useAgentHistory } from './useAgentHistory'
import { importSavedChat } from './importSavedChat'

const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
const date = '2026-01-01T00:00:00Z'
const page: chathistory.MessagePage = {
  chat: { chatId, title: 'Wolves', sourceRevision: 2, createdAt: date, lastMessageAt: date, lastModifiedAt: date },
  revision: 9, hasEarlier: false, hasLater: false,
  messages: [{
    messageId: 'reply', parentId: 'question', runId: 'run', sequence: 3, role: 'assistant',
    isInterrupted: false, status: 'failed', text: 'Partial text', error: 'Disconnected', agent: '', model: '',
  }],
}

function createHistory() {
  const scope = effectScope()
  const conversation: Conversation = {
    turns: ref([]), isAnswerPending: ref(false), ask: async () => undefined,
    getSourcePath: () => null, stop: () => undefined,
  }
  const api: chathistory.ChatHistoryApi = {
    listChats: async () => asValue({ chats: [], revision: 1, nextCursor: '' }),
    searchChats: async () => asValue([]),
    getMessages: vi.fn(async () => asValue(page)),
    turns: {
      beginTurn: vi.fn(async (start: chathistory.TurnStart) => asValue({ ...start, isStarted: true, revision: 3 })),
      appendOutput: async () => asValue(undefined),
      finishTurn: vi.fn(async () => asValue(undefined)),
    },
    renameChat: async () => asValue(undefined),
    deleteChat: async () => asValue(undefined),
    async *watchChanges(_, signal) {
      await new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve()))
      return null
    },
  }
  const history = scope.run(() => useAgentHistory({
    api, chatId, open: async () => undefined, start: async () => undefined, close: () => undefined,
  }, conversation, null))!
  return { history, api, conversation, stop: () => scope.stop() }
}

describe('archived agent tabs', () => {
  it('restores the partial reply and continues from its answer ID', async () => {
    const { history, api, conversation, stop } = createHistory()
    await history.session.restore({ question: '', model: null, turns: [], chatId, isArchived: true }, 'tab')
    expect(conversation.turns.value[0]).toMatchObject({ id: 'reply', text: 'Partial text', state: 'failed' })
    expect(history.title.value).toBe('Wolves')
    const result = await history.session.reserve('Continue')
    expect(result.ok).toBe(true)
    expect(api.turns.beginTurn).toHaveBeenCalledWith(expect.objectContaining({ chatId, parentId: 'reply', text: 'Continue' }))
    stop()
  })

  it('leaves a denied archive unavailable for dispatch', async () => {
    const { history, api, stop } = createHistory()
    vi.mocked(api.getMessages).mockResolvedValueOnce(asFailure({ code: 'permission_denied', message: 'Denied' }))
    await history.session.restore({ question: '', model: null, turns: [], chatId, isArchived: true }, 'tab')
    expect(history.error.value?.code).toBe('permission_denied')
    expect((await history.session.reserve('Continue')).ok).toBe(false)
    expect(api.turns.beginTurn).not.toHaveBeenCalled()
    stop()
  })

  it('reserves the same legacy IDs on retry without guessing a model', async () => {
    const { api, stop } = createHistory()
    const saved = {
      question: 'draft', model: { connectionId: 'chosen', modelId: 'new' },
      turns: [{ id: 'a', voice: 'prompt' as const, text: 'Question' }, { id: 'b', voice: 'response' as const, text: 'Reply' }],
    }
    await importSavedChat(api, chatId, saved)
    await importSavedChat(api, chatId, saved)
    const requests = vi.mocked(api.turns.beginTurn).mock.calls
    expect(requests[0]).toEqual(requests[1])
    expect(requests[0]?.[0]).toMatchObject({ agent: '', model: '', text: 'Question' })
    stop()
  })
})
