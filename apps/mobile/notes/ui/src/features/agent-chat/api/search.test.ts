import { describe, expect, it, vi } from 'vitest'
import { SEARCH_MODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createChatSearch } from './search'

describe('chat list search', () => {
  it('searches the registered collection and keeps a title separate from its messages', async () => {
    const collectionFilter = { pluginId: 'archive', collection: 'chats' }
    const request = { query: 'wolves', kinds: ['plugin'], collectionFilter }
    const target = { ...collectionFilter, groupId: 'chat' }
    const asked: unknown[] = []
    const transport = createCoreTransport({
      search: {
        searchNames: (query) => {
          asked.push(query)
          return { matches: [{ title: 'Wolves', target: { ...target, sourceId: 'chat' } }] }
        },
        searchText: (query) => {
          asked.push(query)
          return {
            results: [
              { title: 'Wolves', text: 'The wolves crossed', target: { ...target, sourceId: 'first' } },
              { title: 'Other', target: { ...target, collection: 'other', sourceId: 'second' } },
            ],
          }
        },
      },
    })
    const search = createChatSearch(createMobileClients(transport).search, collectionFilter.pluginId)
    const result = await search('wolves', new AbortController().signal)

    expect(asked).toMatchObject([
      request,
      { ...request, mode: SEARCH_MODE.HYBRID },
    ])
    expect(result).toStrictEqual({
      ok: true,
      value: [
        { chatId: 'chat', title: 'Wolves', excerpt: '', ranges: [] },
        { chatId: 'chat', messageId: 'first', title: 'Wolves', excerpt: 'The wolves crossed', ranges: [] },
      ],
    })
  })
})

describe('a superseded chat list search', () => {
  it('cancels both of its calls in the core by their ids', async () => {
    const asked: string[] = []
    const canceled: string[] = []
    const transport = createCoreTransport({
      search: {
        searchNames: (query) => {
          asked.push(query.searchId)
          return {}
        },
        searchText: (query) => {
          asked.push(query.searchId)
          return {}
        },
        cancelSearch: ({ searchId }) => {
          canceled.push(searchId)
          return {}
        },
      },
    })
    const controller = new AbortController()
    const search = createChatSearch(createMobileClients(transport).search, 'archive')
    const result = search('wolves', controller.signal)
    controller.abort()
    await result
    await vi.waitFor(() => expect(canceled).toHaveLength(2))
    expect(new Set(canceled).size).toBe(2)
    await vi.waitFor(() => expect([...canceled].sort()).toEqual([...asked].sort()))
  })
})
