import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { createClient, type Transport, type TurnStart } from './index'
import { readChatPage, readMessagePage } from './read'
import { createRetentionClient } from './retention'

function readFixture(method: string, kind = 'response'): unknown {
  const file = new URL(
    `../../../../../../plugins/agents-chat-history/testdata/api/${method}.${kind}.json`,
    import.meta.url,
  )
  return JSON.parse(readFileSync(file, 'utf8'))
}

function createTransport(): Transport {
  return {
    call: async (method) => asValue(readFixture(method)),
    async *stream(method) {
      yield readFixture(method)
      return null
    },
  }
}

describe('device retention', () => {
  it('previews all vaults and confirms the same token without an open vault', async () => {
    const transport = createTransport()
    const client = createRetentionClient({
      call: async (method, request) => {
        expect(request).toEqual(readFixture(method, 'request'))
        return transport.call(method, request)
      },
    })
    expect(await client.getRetention()).toEqual(asValue({ unit: 'forever', count: 0 }))
    const preview = await client.previewRetention({ unit: 'months', count: 6 })
    if (!preview.ok) throw new Error(preview.error.message)
    expect(preview.value.affectedCount).toBe(2)
    expect(await client.confirmRetention(preview.value.token)).toEqual(asValue({ unit: 'months', count: 6 }))
    expect(await client.refreshRetention()).toEqual(asValue({}))
  })

  it('rejects an invalid scope or deletion count', async () => {
    const client = createRetentionClient({
      call: async () => asValue({ unit: 'days', count: 0, token: 'preview', affectedCount: -1 }),
    })
    expect(await client.getRetention()).toMatchObject({ ok: false })
    expect(await client.previewRetention({ unit: 'days', count: 30 })).toMatchObject({ ok: false })
  })
})

describe('chat history', () => {
  it('keeps the revision of a chat distinct from changes elsewhere in its vault', () => {
    const page = readFixture('ListChats') as { chats: { sourceRevision: number; chatId: string }[] }
    const chat = page.chats[0]!
    expect(readChatPage({ ...page, revision: 7 })).toMatchObject({
      ok: true,
      value: { revision: 7, chats: [{ sourceRevision: 2 }] },
    })
    const messages = readFixture('GetMessages') as { chat: typeof chat }
    expect(readMessagePage({ ...messages, revision: 7 }, chat.chatId)).toMatchObject({
      ok: true,
      value: { revision: 7, chat: { sourceRevision: 2 } },
    })
    for (const sourceRevision of [undefined, 0, -1, 1.5, Number.MAX_SAFE_INTEGER + 1]) {
      expect(readChatPage({ ...page, chats: [{ ...chat, sourceRevision }] })).toMatchObject({ ok: false })
      expect(readMessagePage({ ...messages, chat: { ...chat, sourceRevision } }, chat.chatId)).toMatchObject({
        ok: false,
      })
    }
  })

  it('reads the archive examples for both list and message pages', async () => {
    const client = createClient(() => 'writing', createTransport())
    const page = await client.listChats({ sort: 'lastMessageAt', order: 'desc' })
    expect(page).toEqual(asValue(readFixture('ListChats')))
    if (!page.ok) return
    const chatId = page.value.chats[0]!.chatId
    expect(await client.getMessages({ chatId })).toEqual(asValue(readFixture('GetMessages')))
    expect(await client.getMessages({ chatId: 'other' })).toMatchObject({
      ok: false,
      error: { code: 'invalid_response' },
    })
  })

  it('requires the receipt to identify the intended run before dispatch', async () => {
    const client = createClient(() => 'writing', createTransport())
    const start = readFixture('BeginTurn', 'request') as TurnStart
    expect(await client.turns.beginTurn(start)).toEqual(asValue(readFixture('BeginTurn')))
    expect(await client.turns.beginTurn({ ...start, runId: 'other' })).toMatchObject({
      ok: false,
      error: { code: 'invalid_response' },
    })
  })

  it('validates replies against the request sent before the caller changed its input', async () => {
    const client = createClient(() => 'writing', createTransport())
    const start = { ...(readFixture('BeginTurn', 'request') as TurnStart) }
    const query = { chatId: start.chatId }
    const receipt = client.turns.beginTurn(start)
    const page = client.getMessages(query)
    start.runId = 'other'
    query.chatId = 'other'
    expect(await receipt).toEqual(asValue(readFixture('BeginTurn')))
    expect(await page).toEqual(asValue(readFixture('GetMessages')))
  })

  it('discards a response that arrives after a vault change', async () => {
    let vaultId = 'writing'
    const client = createClient(() => vaultId, createTransport())
    const pending = client.listChats({ sort: 'lastModifiedAt', order: 'asc' })
    vaultId = 'reading'
    expect(await pending).toMatchObject({ ok: false, error: { code: 'vault_changed' } })
    expect(await client.deleteChat('old')).toMatchObject({
      ok: false,
      error: { code: 'vault_changed' },
    })
  })

  it('reads the catalogue revision from a change event', async () => {
    const client = createClient(() => 'writing', createTransport())
    const changes = client.watchChanges(0, new AbortController().signal)
    expect(await changes.next()).toEqual({ value: asValue(2), done: false })
    expect(await changes.next()).toEqual({ value: undefined, done: true })
  })

  it('delivers a stream failure to a for-await consumer after the last revision', async () => {
    const error = { code: 'unavailable', message: 'Connection lost' }
    const client = createClient(() => 'writing', {
      ...createTransport(),
      async *stream() {
        yield { revision: 2 }
        return error
      },
    })
    const events = []
    for await (const event of client.watchChanges(0, new AbortController().signal)) {
      events.push(event)
    }
    expect(events).toEqual([asValue(2), asFailure(error)])
  })

  it('ends an aborted subscription without a failure event', async () => {
    const controller = new AbortController()
    const client = createClient(() => 'writing', {
      ...createTransport(),
      async *stream() {
        yield { revision: 2 }
        controller.abort()
        return { code: 'unavailable', message: 'Connection closed' }
      },
    })
    const changes = client.watchChanges(0, controller.signal)
    expect(await changes.next()).toEqual({ value: asValue(2), done: false })
    expect(await changes.next()).toEqual({ value: undefined, done: true })
  })
})
