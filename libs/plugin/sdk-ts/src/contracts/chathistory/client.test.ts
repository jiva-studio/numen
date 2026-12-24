import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { asValue } from '@numen/result'
import { createClient, type ChatHit, type Transport, type TurnStart } from './index'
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
  it('searches the active vault and preserves title-only and message hits', async () => {
    const transport = createTransport()
    const calls: object[] = []
    const client = createClient(() => 'writing', {
      ...transport,
      call: async (method, request) => {
        calls.push({ method, request })
        return transport.call(method, request)
      },
    })
    const { hits } = readFixture('SearchChats') as { hits: readonly ChatHit[] }
    const chatId = hits[0]!.chatId
    expect(await client.searchChats({ query: 'wolves', chatId })).toEqual(asValue(hits))
    expect(calls).toEqual([{ method: 'SearchChats', request: readFixture('SearchChats', 'request') }])
    expect(await client.searchChats({ query: 'wolves' })).toEqual(asValue(hits))
    expect(calls[1]).toEqual({ method: 'SearchChats', request: { query: 'wolves', vaultId: 'writing' } })
  })

  it('rejects search hits outside the chat or with an invalid message anchor', async () => {
    const client = createClient(() => 'writing', createTransport())
    expect(await client.searchChats({ query: 'wolves', chatId: 'other' })).toMatchObject({
      ok: false,
      error: { code: 'invalid_response' },
    })
    const { hits } = readFixture('SearchChats') as { hits: readonly ChatHit[] }
    for (const bad of [
      { ...hits[0], excerpt: '🐾'.repeat(257) },
      { ...hits[1], messageId: 'other' },
      { ...hits[1], excerpt: '🐾'.repeat(257) },
    ]) {
      const malformed = createClient(() => 'writing', {
        ...createTransport(),
        call: async () => asValue({ hits: [bad] }),
      })
      expect(await malformed.searchChats({ query: 'wolves' })).toMatchObject({ ok: false })
    }
  })

  it('keeps the revision of a chat distinct from changes elsewhere in its vault', () => {
    const page = readFixture('ListChats') as { chats: { sourceRevision: number; chatId: string }[] }
    const chat = page.chats[0]!
    expect(readChatPage({ ...page, revision: 7 })).toMatchObject({
      ok: true,
      value: { revision: 7, chats: [{ sourceRevision: 3 }] },
    })
    const messages = readFixture('GetMessages') as { chat: typeof chat }
    expect(readMessagePage({ ...messages, revision: 7 }, chat.chatId)).toMatchObject({
      ok: true,
      value: { revision: 7, chat: { sourceRevision: 3 } },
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

  it('discards a response that arrives after a vault change', async () => {
    let vaultId = 'writing'
    const client = createClient(() => vaultId, createTransport())
    const pending = client.listChats({ sort: 'lastModifiedAt', order: 'asc' })
    const search = client.searchChats({ query: 'wolves' })
    vaultId = 'reading'
    expect(await pending).toMatchObject({ ok: false, error: { code: 'vault_changed' } })
    expect(await search).toMatchObject({ ok: false, error: { code: 'vault_changed' } })
    expect(await client.deleteChat('old')).toMatchObject({
      ok: false,
      error: { code: 'vault_changed' },
    })
  })

  it('reads the catalogue revision from a change event', async () => {
    const client = createClient(() => 'writing', createTransport())
    const changes = client.watchChanges(0, new AbortController().signal)
    expect(await changes.next()).toEqual({ value: 3, done: false })
    await changes.return(null)
  })
})
