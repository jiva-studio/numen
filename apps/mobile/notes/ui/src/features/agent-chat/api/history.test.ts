import { afterEach, describe, expect, it } from 'vitest'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator, getLanguage } from '@numen/ui'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal, waitForStream } from '@/shared/testing/pluginFetch'
import { createChatHistoryApi } from './history'

const base = 'http://127.0.0.1:41234'
const service = 'test.chat-history.service'
const vaultId = 'vault-1'
const chatId = '11111111-1111-4111-8111-111111111111'
const questionId = '22222222-2222-4222-8222-222222222222'
const answerId = '33333333-3333-4333-8333-333333333333'
const runId = '44444444-4444-4444-8444-444444444444'
const summary = {
  chatId,
  sourceRevision: 1,
  title: 'Article draft',
  createdAt: '2026-01-01T14:00:00Z',
  lastMessageAt: '2026-01-02T15:00:00.123456789Z',
  lastModifiedAt: '2026-01-03T16:00:00Z',
}
const query = { sort: 'lastModifiedAt', order: 'asc' } as const
const page = { chats: [summary], revision: 7, nextCursor: 'opaque-cursor' }
const question = {
  messageId: questionId,
  runId,
  parentId: '',
  sequence: 0,
  isInterrupted: false,
  role: 'user',
  text: 'What should the opening say?',
  at: summary.lastMessageAt,
  status: 'completed',
  agent: '',
  model: '',
  error: '',
}
const answer = {
  messageId: answerId,
  runId,
  parentId: questionId,
  sequence: 0,
  isInterrupted: true,
  role: 'assistant',
  text: '',
  status: 'pending',
  agent: 'Numen',
  model: 'model-1',
  error: '',
}
const messages = {
  chat: summary,
  messages: [question, answer],
  hasEarlier: true,
  hasLater: false,
  revision: 7,
}
const start = {
  chatId,
  runId,
  questionId,
  answerId,
  parentId: '',
  text: question.text,
  agent: answer.agent,
  model: answer.model,
}

function createHistory(answers: Readonly<Record<string, unknown>>, getVaultId = () => vaultId) {
  const plugin = createPluginFetch(answers)
  const caller = createPluginCaller(base, 'token', plugin.fetch)
  return { plugin, history: createChatHistoryApi(caller, service, getVaultId) }
}

afterEach(() => setPluginLocales([], { createTranslator, getLanguage }))

describe('chat history', () => {
  it('reads only metadata and sends the opaque cursor with the same sort on the next call', async () => {
    const { history, plugin } = createHistory({
      ListChats: { ...page, chats: [{ ...summary, messages: [question] }] },
    })
    const first = await history.listChats(query)
    expect(first).toStrictEqual({ ok: true, value: page })
    if (!first.ok) throw new Error(first.error.message)
    await history.listChats({ ...query, cursor: first.value.nextCursor })
    expect(plugin.requests.map((request) => request.body)).toStrictEqual([
      { vaultId, ...query, cursor: '', limit: 20 },
      { vaultId, ...query, cursor: 'opaque-cursor', limit: 20 },
    ])
    expect(plugin.requests[0]?.url).toBe(`${base}/${service}/ListChats`)
  })

  it('loads the latest messages or a page at, before or after an anchor', async () => {
    const { history, plugin } = createHistory({ GetMessages: messages })
    expect(await history.getMessages({ chatId })).toStrictEqual({ ok: true, value: messages })
    await history.getMessages({ chatId, messageId: answerId })
    await history.getMessages({ chatId, beforeId: questionId, limit: 10 })
    await history.getMessages({ chatId, afterId: answerId })
    expect(plugin.getRequests('GetMessages').map((request) => request.body)).toStrictEqual([
      { vaultId, chatId, limit: 20 },
      { vaultId, chatId, messageId: answerId, limit: 20 },
      { vaultId, chatId, beforeId: questionId, limit: 10 },
      { vaultId, chatId, afterId: answerId, limit: 20 },
    ])
  })

  it('keeps a failed cursor distinct from an empty archive', async () => {
    const { history } = createHistory({
      ListChats: new PluginRefusal('failed_precondition', 'chat changed', 412),
    })
    expect(await history.listChats({ ...query, cursor: 'old' })).toStrictEqual({
      ok: false,
      error: { code: 'failed_precondition', message: 'chat changed' },
    })
  })

  it('translates the message of a failed call and of a failed watch', async () => {
    setPluginLocales(
      [{ id: service, locales: { en: '{"error.chatChanged": "chat {name} changed"}' } }],
      { createTranslator, getLanguage },
    )
    const refusal = new PluginRefusal('failed_precondition', 'error.chatChanged', 412, {
      name: 'Draft',
    })
    const { history } = createHistory({ ListChats: refusal, WatchChanges: refusal })
    const failure = {
      ok: false,
      error: { code: 'failed_precondition', message: 'chat Draft changed' },
    }

    expect(await history.listChats(query)).toStrictEqual(failure)
    expect(await history.watchChanges(1, new AbortController().signal).next()).toStrictEqual({
      done: false,
      value: failure,
    })
  })

  it('rejects malformed metadata and a transcript of another chat', async () => {
    const { history } = createHistory({
      ListChats: { ...page, chats: [{ ...summary, lastMessageAt: 'unknown' }] },
      GetMessages: messages,
    })
    const failure = { ok: false, error: { code: 'invalid_response' } }
    expect(await history.listChats(query)).toMatchObject(failure)
    expect(await history.getMessages({ chatId: answerId })).toMatchObject(failure)
  })

  it('discards a late response and blocks further calls after a vault switch', async () => {
    let current = vaultId
    const { history, plugin } = createHistory({ ListChats: page }, () => current)
    const pending = history.listChats(query)
    current = 'vault-2'
    const failure = { ok: false, error: { code: 'vault_changed' } }
    expect(await pending).toMatchObject(failure)
    expect(await history.deleteChat(chatId)).toMatchObject(failure)
    expect(plugin.requests).toHaveLength(1)
  })

  it('keeps a repeated reservation distinct from permission to dispatch', async () => {
    const receipt = { chatId, runId, answerId, isStarted: false, revision: 7 }
    const { history, plugin } = createHistory({ BeginTurn: receipt })
    expect(await history.turns.beginTurn(start)).toStrictEqual({ ok: true, value: receipt })
    expect(plugin.getRequests('BeginTurn')[0]?.body).toStrictEqual({ vaultId, ...start })
  })

  it('rejects a receipt for another run', async () => {
    const { history } = createHistory({
      BeginTurn: { chatId, runId: questionId, answerId, isStarted: true, revision: 7 },
    })
    expect(await history.turns.beginTurn(start)).toMatchObject({
      ok: false,
      error: { code: 'invalid_response' },
    })
  })

  it('writes the complete answer and sends changes to one chat in the current vault', async () => {
    const { history, plugin } = createHistory({
      FinishTurn: {},
      RenameChat: {},
      DeleteChat: {},
    })
    const end = { chatId, runId, sequence: 1, text: 'First part and the rest', status: 'completed' } as const
    const saved = { ok: true, value: undefined }
    expect(await history.turns.finishTurn(end)).toStrictEqual(saved)
    expect(await history.renameChat(chatId, 'New title')).toStrictEqual(saved)
    expect(await history.deleteChat(chatId)).toStrictEqual(saved)
    expect(plugin.requests.map(({ method, body }) => ({ method, body }))).toStrictEqual([
      { method: 'FinishTurn', body: { vaultId, ...end, error: '' } },
      { method: 'RenameChat', body: { vaultId, chatId, title: 'New title' } },
      { method: 'DeleteChat', body: { vaultId, chatId } },
    ])
  })

  it('watches changes from the last seen revision and releases the stream on abort', async () => {
    const { history, plugin } = createHistory({})
    const controller = new AbortController()
    const changes = history.watchChanges(7, controller.signal)
    const next = changes.next()
    const stream = await waitForStream(plugin)
    expect(stream.request.url).toBe(`${base}/${service}/WatchChanges`)
    expect(stream.request.headers.get('Authorization')).toBe('Bearer token')
    expect(stream.request.method).toBe('WatchChanges')
    expect(stream.request.body).toStrictEqual({ vaultId, revision: 7 })
    stream.send({ revision: 8 })
    expect(await next).toStrictEqual({ done: false, value: { ok: true, value: 8 } })
    const end = changes.next()
    controller.abort()
    expect(await end).toStrictEqual({ done: true, value: undefined })
  })

  it('delivers a rejected subscription as a result before closing', async () => {
    const { history, plugin } = createHistory({})
    const changes = history.watchChanges(7, new AbortController().signal)
    const first = changes.next()
    const stream = await waitForStream(plugin)
    stream.fail('unavailable', 'Disconnected')
    expect(await first).toStrictEqual({
      done: false,
      value: { ok: false, error: { code: 'unavailable', message: 'Disconnected' } },
    })
    expect(await changes.next()).toStrictEqual({ done: true, value: undefined })
  })
})
