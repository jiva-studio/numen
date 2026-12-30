import { flushPromises } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { browserClock } from '@numen/ui'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createChatHistoryApi } from '../api/history'
import type { Ask } from '../lib/chat'
import { useChats } from './useChats'

const chatId = '11111111-1111-4111-8111-111111111111'
const answerId = '22222222-2222-4222-8222-222222222222'
const runId = '33333333-3333-4333-8333-333333333333'
const at = '2026-01-01T00:00:00Z'
const summary = {
  chatId,
  sourceRevision: 1,
  title: 'Draft',
  createdAt: at,
  lastModifiedAt: at,
  lastMessageAt: at,
}
const list = { chats: [summary], revision: 4, nextCursor: '' }
const messages = {
  chat: summary,
  revision: 4,
  hasEarlier: false,
  hasLater: false,
  messages: [
    {
      messageId: answerId,
      role: 'assistant',
      runId,
      sequence: 0,
      text: '',
      status: 'pending',
      isInterrupted: true,
      parentId: '',
      agent: 'numen',
      model: 'local',
      error: '',
      at,
    },
  ],
}

function createTalk(
  ask: Ask,
  answers: Readonly<Record<string, unknown>> = {},
  beforeModel?: Promise<void>,
) {
  const plugin = createPluginFetch({
    ListChats: list,
    GetMessages: messages,
    BeginTurn: (request: object) => ({ ...request, isStarted: true, revision: 5 }),
    FinishTurn: {},
    ...answers,
  })
  const caller = createPluginCaller('http://127.0.0.1:41234', 'token', plugin.fetch)
  const history = createChatHistoryApi(caller, 'test.chat-history.service', () => 'garden')
  const rejected: (string | undefined)[][] = []
  const talk = useChats({
    history,
    ask,
    undo: () => Promise.resolve(asValue({ undone: [], kept: [] })),
    readRunReplies: () => Promise.resolve(new Map()),
    onRejected: (text, reason) => {
      rejected.push([text, reason])
    },
    now: 'Now',
    vaultId: 'garden',
    clock: browserClock,
    storage: createMemoryStorage(),
    getModel: async () => {
      await beforeModel
      return asValue({ connectionId: 'numen', value: 'local', title: 'Local' })
    },
  })
  return { plugin, talk, rejected, archive: talk.archive! }
}

const ask: Ask = () => Promise.resolve(asValue({ text: 'Answer' }))

function createPagedTalk(ask: Ask) {
  const ids: string[] = Array.from({ length: 80 }, () => crypto.randomUUID())
  const getPage = (start: number) => ({
    ...messages,
    messages: ids.slice(start, start + 20).map((messageId) => ({
      ...messages.messages[0],
      messageId,
      status: 'completed',
      isInterrupted: false,
    })),
    hasEarlier: start > 0,
    hasLater: start < 60,
  })
  const client = createTalk(ask, {
    GetMessages: (query: { beforeId?: string; chatId: string }) => {
      if (query.chatId !== chatId)
        return { ...messages, chat: { ...summary, chatId: query.chatId } }
      return getPage(query.beforeId ? ids.indexOf(query.beforeId) - 20 : 60)
    },
  })
  return { ...client, ids }
}

describe('the saved chats', () => {
  it('pages through titles without fetching messages and starts a separate chat from home', async () => {
    const { plugin, talk, archive } = createTalk(ask, {
      ListChats: (request: { cursor: string }) =>
        request.cursor ? { ...list, chats: [] } : { ...list, nextCursor: 'next' },
    })
    await archive.catalogue.load()
    await archive.catalogue.loadMore()
    expect(archive.catalogue.page.value?.chats).toStrictEqual([summary])
    expect(plugin.getRequests('GetMessages')).toHaveLength(0)
    talk.send('Another topic', null)
    await flushPromises()
    expect(plugin.getRequests('BeginTurn')[0]?.body).toMatchObject({ parentId: '' })
    expect(talk.chats.value[0]?.id).not.toBe(chatId)
  })

  it('rejects a page that misses its target and keeps the previous chat', async () => {
    const { archive, talk } = createTalk(ask)
    const result = await archive.readTarget({ chatId, messageId: runId }, () => true)
    expect(result.ok).toBe(false)
    expect(talk.chats.value).toEqual([])
    expect(archive.opened.value).toBeNull()
  })

  it('prepends an earlier page without replacing the target', async () => {
    const older = { ...messages.messages[0], messageId: runId, text: 'Earlier question' }
    const { archive, talk, plugin } = createTalk(ask, {
      GetMessages: (query: { beforeId?: string }) =>
        query.beforeId
          ? { ...messages, messages: [older], hasLater: true }
          : { ...messages, hasEarlier: true },
    })
    await archive.readTarget({ chatId, messageId: answerId }, () => true)
    await archive.loadEarlier()
    expect(plugin.getRequests('GetMessages')[1]?.body).toMatchObject({ beforeId: answerId })
    expect(talk.chats.value[0]?.turns.map((turn) => turn.messageId)).toEqual([runId, answerId])
    expect(archive.opened.value?.hasEarlier).toBe(false)
  })

  it('settles an interrupted turn before continuing from its message', async () => {
    const { plugin, talk, archive } = createTalk(ask)
    await archive.open({ chatId })
    expect(talk.chats.value[0]?.turns[0]?.text).toBe('The reply was interrupted.')
    talk.send('Continue', chatId)
    await flushPromises()
    expect(plugin.requests.map((request) => request.method)).toEqual([
      'GetMessages',
      'FinishTurn',
      'GetMessages',
      'BeginTurn',
      'FinishTurn',
      'ListChats',
    ])
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      runId,
      sequence: 1,
      status: 'interrupted',
      text: '',
    })
    expect(plugin.getRequests('BeginTurn')[0]?.body).toMatchObject({ chatId, parentId: answerId })
  })

  it('keeps the loaded pages when the list is read again after a change', async () => {
    let revision = 4
    const second = { ...summary, chatId: runId, title: 'Second' }
    const { archive } = createTalk(ask, {
      ListChats: (request: { cursor: string }) =>
        request.cursor
          ? { ...list, revision, chats: [second] }
          : { ...list, revision, nextCursor: 'next' },
    })
    await archive.catalogue.load()
    await archive.catalogue.loadMore()
    revision = 5
    await archive.catalogue.load()
    expect(archive.catalogue.page.value?.revision).toBe(5)
    expect(archive.catalogue.page.value?.chats.map((chat) => chat.chatId)).toEqual([chatId, runId])
  })

  it('keeps three pages, restores the latest parent, and discards a replaced chat', async () => {
    const { archive, talk, plugin, ids } = createPagedTalk(ask)
    await archive.open({ chatId })
    for (let i = 0; i < 3; i++) await archive.loadEarlier()
    expect(talk.chats.value[0]?.turns.map((turn) => turn.messageId)).toEqual(ids.slice(0, 60))
    expect(archive.opened.value?.hasLater).toBe(true)
    talk.send('Continue', chatId)
    await flushPromises()
    expect(plugin.getRequests('BeginTurn')[0]?.body).toMatchObject({ parentId: ids[79] })
    await archive.open({ chatId: runId })
    expect(talk.chats.value.map((chat) => chat.id)).toEqual([runId])
  })

  it('finishes the reserved turn without replacing the conversation opened during model lookup', async () => {
    let resume: () => void = () => undefined
    const waiting = new Promise<void>((resolve) => {
      resume = resolve
    })
    const { talk, archive, plugin } = createTalk(
      ask,
      {
        GetMessages: (query: { chatId: string }) => ({
          ...messages,
          chat: { ...summary, chatId: query.chatId },
        }),
      },
      waiting,
    )
    await archive.open({ chatId })
    talk.send('Write', chatId)
    await flushPromises()
    await archive.open({ chatId: runId })
    resume()
    await flushPromises()
    expect(plugin.getRequests('BeginTurn')[0]?.body).toMatchObject({ chatId })
    expect(plugin.getRequests('FinishTurn').at(-1)?.body).toMatchObject({ chatId, text: 'Answer' })
    expect(talk.chats.value.map((chat) => chat.id)).toEqual([runId])
    expect(archive.opened.value?.chatId).toBe(runId)
  })

  it('replaces the reserved answer after reopening a chat during a reply', async () => {
    let resume: () => void = () => undefined
    const waiting = new Promise<void>((resolve) => {
      resume = resolve
    })
    let start: { questionId: string; answerId: string; runId: string }
    const { archive, talk } = createTalk(
      async () => {
        await waiting
        return asValue({ text: 'Answer' })
      },
      {
        BeginTurn: (request: typeof start) => {
          start = request
          return { ...request, isStarted: true, revision: 5 }
        },
        GetMessages: (query: { chatId: string }) => {
          if (query.chatId !== chatId)
            return { ...messages, chat: { ...summary, chatId: query.chatId } }
          const reserved = { ...messages.messages[0], runId: start.runId, isInterrupted: false }
          return {
            ...messages,
            messages: [
              {
                ...reserved,
                messageId: start.questionId,
                role: 'user',
                text: 'Write',
                status: 'completed',
              },
              { ...reserved, messageId: start.answerId, parentId: start.questionId },
            ],
          }
        },
      },
    )
    talk.send('Write', chatId)
    await flushPromises()
    await archive.open({ chatId: runId })
    await archive.open({ chatId })
    resume()
    await flushPromises()
    expect(talk.chats.value[0]?.turns.map((turn) => turn.text)).toEqual(['Write', 'Answer'])
  })

  it('keeps the older window and its later page after an answer is saved', async () => {
    let resume: () => void = () => undefined
    const waiting = new Promise<void>((resolve) => {
      resume = resolve
    })
    const { archive, talk, plugin, ids } = createPagedTalk(async () => {
      await waiting
      return asValue({ text: 'Answer' })
    })
    await archive.open({ chatId })
    talk.send('Write', chatId)
    await flushPromises()
    for (let i = 0; i < 3; i++) await archive.loadEarlier()
    resume()
    await flushPromises()
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({ chatId, text: 'Answer' })
    expect(archive.opened.value?.hasLater).toBe(true)
    expect(talk.chats.value[0]?.turns.map((turn) => turn.messageId)).toEqual(ids.slice(0, 60))
  })

  it('finishes a stopped reply once with its visible text', async () => {
    const { talk, plugin } = createTalk(() =>
      Promise.resolve(asValue({ text: 'Partial', isStopped: true })),
    )
    talk.send('Write', null)
    await flushPromises()
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      sequence: 1,
      text: 'Partial',
      status: 'stopped',
    })
  })

  it('checks the saved answer after two lost acknowledgements', async () => {
    let savedRun = ''
    const { talk, plugin } = createTalk(ask, {
      BeginTurn: (request: { runId: string }) => {
        savedRun = request.runId
        return { ...request, isStarted: true, revision: 5 }
      },
      FinishTurn: new PluginRefusal('unavailable', 'lost acknowledgement', 503),
      GetMessages: (request: { chatId: string; messageId: string }) => ({
        ...messages,
        chat: { ...summary, chatId: request.chatId },
        messages: [
          {
            ...messages.messages[0],
            messageId: request.messageId,
            runId: savedRun,
            status: 'completed',
            isInterrupted: false,
            text: 'Answer',
          },
        ],
      }),
    })
    talk.send('Write', null)
    await flushPromises()
    expect(plugin.getRequests('FinishTurn')).toHaveLength(2)
    expect(plugin.getRequests('GetMessages')).toHaveLength(1)
    expect(talk.chats.value[0]?.turns.at(-1)?.text).toBe('Answer')
  })

  it('reports a failed save and does not ask the agent', async () => {
    const { talk, rejected, plugin } = createTalk(ask, {
      BeginTurn: new PluginRefusal('failed_precondition', 'chat changed', 412),
    })
    talk.send('Save this', chatId)
    await flushPromises()
    expect(rejected).toEqual([['Save this', 'chat changed']])
    expect(talk.chats.value).toStrictEqual([])
    expect(plugin.getRequests('FinishTurn')).toHaveLength(0)
  })

  it('saves the entire answer once and uses the original run for undo', async () => {
    const { plugin, talk } = createTalk((question, show) => {
      show({ step: '', text: 'First', isRunning: true })
      show({ step: 'Reading', text: 'First', isRunning: true })
      show({ step: '', text: 'First part', isRunning: true })
      return Promise.resolve(asValue({ text: 'First part.', run: question.runId! }))
    })
    talk.send('Write a draft', null)
    await flushPromises()
    const run = talk.chats.value[0]?.turns.at(-1)?.run
    expect(run).toBeTruthy()
    expect(plugin.getRequests('BeginTurn')[0]?.body).toMatchObject({ runId: run })
    expect(plugin.getRequests('FinishTurn')).toHaveLength(1)
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      runId: run,
      sequence: 1,
      text: 'First part.',
      status: 'completed',
    })
    expect(talk.card.value?.actions).toEqual(['undo'])
  })

  it('preserves the space between two streamed messages in the saved reply', async () => {
    const first = 'Checking notes... '
    const whole = first + '\n\nFound the draft.'
    const { plugin, talk } = createTalk((_question, show) => {
      show({ step: '', text: first, isRunning: true })
      show({ step: '', text: whole, isRunning: true })
      return Promise.resolve(asValue({ text: whole }))
    })
    talk.send('Find the draft', null)
    await flushPromises()
    expect(plugin.getRequests('FinishTurn')).toHaveLength(1)
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      sequence: 1,
      text: whole,
      status: 'completed',
    })
  })

  it('accepts a corrected final answer after an in-memory preview', async () => {
    const { plugin, talk } = createTalk((_question, show) => {
      show({ step: '', text: 'First part ', isRunning: true })
      return Promise.resolve(asValue({ text: 'First part\n\nSecond part' }))
    })
    talk.send('Write a draft', null)
    await flushPromises()
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      sequence: 1,
      text: 'First part\n\nSecond part',
      status: 'completed',
    })
    expect(talk.chats.value[0]?.turns.at(-1)?.text).toContain('Second part')
  })

  it('never dispatches a question when the retry reports an existing reservation', async () => {
    let attempts = 0
    let calls = 0
    let reserved: { answerId: string; runId: string; chatId: string } | undefined
    const { talk, plugin } = createTalk(
      () => {
        calls++
        return Promise.resolve(asFailure('Unexpected dispatch'))
      },
      {
        BeginTurn: (request: { answerId: string; runId: string; chatId: string }) => {
          reserved = request
          return ++attempts === 1
            ? new PluginRefusal('unavailable', 'lost acknowledgement', 503)
            : { ...request, isStarted: false, revision: 5 }
        },
        GetMessages: () => ({
          ...messages,
          chat: { ...summary, chatId: reserved!.chatId },
          messages: [
            {
              ...messages.messages[0],
              messageId: reserved!.answerId,
              runId: reserved!.runId,
            },
          ],
        }),
      },
    )
    talk.send('Start', null)
    await flushPromises()
    const requests = plugin.getRequests('BeginTurn')
    expect(requests).toHaveLength(2)
    expect(requests[1]?.body).toStrictEqual(requests[0]?.body)
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      runId: reserved!.runId,
      sequence: 1,
      text: '',
      status: 'interrupted',
    })
    expect(calls).toBe(0)
    expect(talk.card.value).toBeNull()
  })

  it('saves an agent failure without discarding the text streamed before it', async () => {
    const { plugin, talk } = createTalk((_question, show) => {
      show({ step: '', text: 'A draft', isRunning: true })
      return Promise.resolve(asFailure('Connection lost'))
    })
    talk.send('Start', null)
    await flushPromises()
    expect(plugin.getRequests('FinishTurn')[0]?.body).toMatchObject({
      sequence: 1,
      text: 'A draft',
      status: 'failed',
      error: 'Connection lost',
    })
  })
})
