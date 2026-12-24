import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { asValue } from '@numen/result'
import { createClient, type Transport, type TurnStart } from './index'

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

describe('chat history', () => {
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
    expect(await client.beginTurn(start)).toEqual(asValue(readFixture('BeginTurn')))
    expect(await client.beginTurn({ ...start, runId: 'other' })).toMatchObject({
      ok: false,
      error: { code: 'invalid_response' },
    })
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
    expect(await changes.next()).toEqual({ value: 3, done: false })
    await changes.return(null)
  })
})
