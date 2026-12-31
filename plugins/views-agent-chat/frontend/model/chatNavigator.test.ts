import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { readChatTarget, type ChatOpening } from '../lib/chatTarget'
import { t } from '../lib/t'
import { createChatNavigator } from './chatNavigator'

const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
const messageId = 'ad202bda-c58c-4fbb-b70f-0612fdcfeb93'
const other = 'bb57d76e-490f-47c1-8c05-d218d94aa086'
const date = '2026-01-01T00:00:00Z'
const message: chathistory.SavedMessage = {
  messageId,
  runId: other,
  parentId: '',
  role: 'assistant',
  text: '🐺 **Волки**',
  sequence: 1,
  isInterrupted: false,
  status: 'completed',
  agent: 'Numen',
  model: 'local',
  error: '',
}
const page: chathistory.MessagePage = {
  chat: {
    chatId,
    sourceRevision: 4,
    title: 'Wolves',
    createdAt: date,
    lastModifiedAt: date,
    lastMessageAt: date,
  },
  revision: 9,
  hasEarlier: true,
  hasLater: true,
  messages: [message, { ...message, messageId: other }],
}

function createReader() {
  const queries: chathistory.MessageQuery[] = []
  const opened: ChatOpening[] = []
  const navigator = createChatNavigator(
    {
      getMessages: (query) => {
        queries.push(query)
        return Promise.resolve(asValue(page))
      },
    },
    (opening) => {
      opened.push(opening)
      return Promise.resolve()
    },
  )
  return { navigator, queries, opened }
}

describe('opening a saved chat', () => {
  it('reads a palette command for a conversation or a message and rejects an invalid target', () => {
    expect(readChatTarget({ 'group-id': chatId })).toMatchObject({ chatId })
    expect(readChatTarget({ 'group-id': chatId, 'source-id': messageId })).toMatchObject({
      chatId,
      messageId,
    })
    expect(readChatTarget({ 'group-id': chatId, 'source-id': 'invalid' })).toBeUndefined()
  })

  it('requests the latest page for a title and the anchored page for each message', async () => {
    const { navigator, queries, opened } = createReader()
    await navigator.open({ chatId })
    await navigator.open({ chatId, messageId })
    await navigator.open({ chatId, messageId: other })
    expect(queries).toStrictEqual([{ chatId }, { chatId, messageId }, { chatId, messageId: other }])
    expect(opened).toStrictEqual([
      { page },
      { page, focus: { messageId } },
      { page, focus: { messageId: other } },
    ])
  })

  it('preserves UTF-16 offsets in the original Markdown at the matching revision', async () => {
    const { navigator, opened } = createReader()
    const span = { from: 5, to: 10 }
    await navigator.open({ chatId, messageId, match: { revision: 4, span } })
    expect(message.text.slice(span.from, span.to)).toBe('Волки')
    expect(opened[0]?.focus).toStrictEqual({ messageId, span })
  })

  it.each([
    { from: 0, to: 2 },
    { from: 0, to: message.text.length },
    { from: 2, to: message.text.length },
  ])('keeps a range at the message boundaries %j', async (span) => {
    const { navigator, opened } = createReader()
    await navigator.open({ chatId, messageId, match: { revision: 4, span } })
    expect(opened[0]?.focus).toStrictEqual({ messageId, span })
  })

  it.each([
    { revision: 3, span: { from: 5, to: 10 } },
    { revision: 4, span: { from: 2.5, to: 5 } },
    { revision: 4, span: { from: 2, to: 5.5 } },
    { revision: 4, span: { from: 8, to: 4 } },
    { revision: 4, span: { from: 1, to: 2 } },
    { revision: 4, span: { from: 0, to: 1 } },
    { revision: 4, span: { from: -1, to: 5 } },
    { revision: 4, span: { from: 5, to: 100 } },
    { revision: 4, span: { from: 6, to: 6 } },
  ])('keeps the anchor but drops an invalid or outdated range %j', async (match) => {
    const { navigator, opened } = createReader()
    await navigator.open({ chatId, messageId, match })
    expect(opened[0]?.focus).toStrictEqual({ messageId })
  })

  it('rejects an unrelated chat or a missing message without switching tabs', async () => {
    const { navigator, opened } = createReader()
    const failure = { ok: false, error: { code: 'not_found', message: t('chat.unavailable') } }
    expect(await navigator.open({ chatId: other })).toStrictEqual(failure)
    expect(await navigator.open({ chatId, messageId: chatId })).toStrictEqual(failure)
    expect(opened).toHaveLength(0)
  })

  it('reports an unavailable link when the vault has no such message', async () => {
    const navigator = createChatNavigator(
      { getMessages: () => Promise.resolve(asFailure({ code: 'not_found', message: 'missing' })) },
      () => Promise.reject(new Error('unexpected tab')),
    )
    expect(await navigator.open({ chatId, messageId })).toStrictEqual({
      ok: false,
      error: { code: 'not_found', message: t('chat.unavailable') },
    })
  })

  it('discards a late read and invalidates a pending tab activation', async () => {
    const { navigator, opened } = createReader()
    const earlier = navigator.open({ chatId, messageId })
    await navigator.open({ chatId, messageId: other })
    await earlier
    expect(opened.map((one) => one.focus?.messageId)).toEqual([other])

    const applied: ChatOpening[] = []
    const next = createChatNavigator(
      { getMessages: () => Promise.resolve(asValue(page)) },
      async (opening, isCurrent) => {
        await Promise.resolve()
        if (isCurrent()) applied.push(opening)
      },
    )
    const pending = next.open({ chatId })
    await Promise.resolve()
    next.cancel()
    await pending
    expect(applied).toEqual([])
  })
})
