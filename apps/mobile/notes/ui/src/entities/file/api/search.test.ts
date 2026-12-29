/**
 * The search of the text of the vault, asked through the real search client of a SearchService held in memory.
 */
import { describe, expect, it, vi } from 'vitest'
import { Code, ConnectError } from '@connectrpc/connect'
import { SEARCH_MODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createFileApi } from './files'

describe('createFileApi.findText', () => {
  it('keeps chat selectors separate from file paths and respects the source filter', async () => {
    const asked: { kinds: string[]; resultsPerSource: number }[] = []
    const owner = {
      pluginId: 'test.history',
      collection: 'chats',
      groupId: 'thread',
      at: '2026-12-24T10:00:00Z',
    }
    const transport = createCoreTransport({
      search: {
        searchNames: () => ({ matches: [] }),
        searchText: (request) => {
          asked.push({ kinds: request.kinds, resultsPerSource: request.resultsPerSource })
          return {
            results: [
              { path: 'Draft.md', text: 'Wolves' },
              {
                kind: 'chat',
                title: 'Draft',
                text: 'Wolves',
                target: { ...owner, sourceId: 'first' },
              },
              {
                kind: 'chat',
                title: 'Draft',
                text: 'Wolves',
                target: { ...owner, sourceId: 'second' },
              },
              { kind: 'chat', path: 'wrong.md', text: 'Wolves', target: owner },
            ],
          }
        },
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')
    const signal = new AbortController().signal
    const mixed = await search.findSources!('wolves', signal, 'words', 'all')
    const chats = await search.findSources!('wolves', signal, 'words', 'chats')
    expect(asked).toEqual([
      { kinds: ['note', 'file', 'plugin'], resultsPerSource: 0 },
      { kinds: ['plugin'], resultsPerSource: 50 },
    ])
    expect(mixed.ok && [...mixed.value.files.keys()]).toEqual(['Draft.md'])
    expect(mixed.ok && mixed.value.collections.map((hit) => hit.sourceId)).toEqual([
      'first',
      'second',
    ])
    expect(chats.ok && chats.value.files.size).toBe(0)
    expect(chats.ok && chats.value.collections).toHaveLength(2)
  })

  it('gets chats of Chat History past better matches of other collections', async () => {
    type Request = {
      kinds: string[]
      limit: number
      collectionFilter?: { pluginId: string; collection: string }
    }
    const archive = { pluginId: 'test.archive', collection: 'chats' }
    const history = { pluginId: 'test.history', collection: 'chats' }
    const pages = { pluginId: 'test.history', collection: 'pages' }
    const owners = [...Array.from({ length: 50 }, () => archive), pages, history]
    const sources = [
      { path: 'Wolves.md', title: 'Wolves' },
      ...owners.map((owner, index) => ({
        title: 'Wolves',
        target: { ...owner, groupId: owner.pluginId, sourceId: String(index) },
      })),
    ]
    // The collection filter narrows the plugin sources alone, before the limit, as in the core.
    const select = ({ kinds, limit, collectionFilter }: Request) =>
      sources
        .filter((source) => {
          if (!('target' in source)) return kinds.includes('note')
          if (!kinds.includes('plugin')) return false
          if (!collectionFilter) return true
          return (
            source.target.pluginId === collectionFilter.pluginId &&
            source.target.collection === collectionFilter.collection
          )
        })
        .slice(0, limit)
    const transport = createCoreTransport({
      search: {
        searchNames: (request) => ({ matches: select(request) }),
        searchText: (request) => ({
          results: select(request).map((source) => ({ ...source, text: 'Wolves' })),
        }),
      },
    })
    const search = createFileApi(createMobileClients(transport), history.pluginId)
    const signal = new AbortController().signal
    const chats = await search.findSources!('wolves', signal, 'words', 'chats')
    const mixed = await search.findSources!('wolves', signal, 'words', 'all')
    const getOwners = (result: typeof chats) =>
      result.ok && result.value.collections.map((hit) => hit.pluginId)
    expect(getOwners(chats)).toEqual(['test.history', 'test.history'])
    expect(getOwners(mixed)).toEqual(['test.history', 'test.history'])
    expect(mixed.ok && [...mixed.value.files.keys()]).toEqual(['Wolves.md'])
  })

  it('leaves out a chats collection that another plugin answers', async () => {
    const target = { pluginId: 'test.archive', collection: 'chats', groupId: 'thread' }
    const transport = createCoreTransport({
      search: {
        searchNames: () => ({ matches: [{ title: 'Draft', target }] }),
        searchText: () => ({ results: [{ title: 'Draft', text: 'Wolves', target }] }),
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')
    const result = await search.findSources!('wolves', new AbortController().signal, 'words', 'all')
    expect(result.ok && result.value.collections).toEqual([])
  })

  it('opens a matching collection title without a message', async () => {
    const transport = createCoreTransport({
      search: {
        searchNames: (request) => {
          expect(request.kinds).toEqual(['plugin'])
          return {
            matches: [
              {
                title: 'Draft',
                target: {
                  pluginId: 'test.history',
                  collection: 'chats',
                  groupId: 'thread',
                  sourceId: 'thread',
                },
              },
            ],
          }
        },
        searchText: () => ({ results: [] }),
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')
    const result = await search.findSources!('draft', new AbortController().signal, 'words', 'all')
    expect(result.ok && result.value.collections).toMatchObject([
      { title: 'Draft', groupId: 'thread', excerpt: [] },
    ])
  })

  it('asks for words or meaning and answers each file once, best first', async () => {
    const asked: { query: string; mode: number; searchId: string }[] = []
    const transport = createCoreTransport({
      search: {
        searchNames: () => ({ matches: [] }),
        searchText: (request) => {
          asked.push({ query: request.query, mode: request.mode, searchId: request.searchId })
          return {
            results: [
              { path: 'Beds/Tomatoes.md', text: 'Stake them in June' },
              { path: 'Plans/Watering schedule.md', text: 'Water the tomatoes in June' },
              { path: 'Beds/Tomatoes.md', text: 'June harvest' },
            ],
          }
        },
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')

    const signal = new AbortController().signal
    const answer = await search.findText('june', signal, 'words')
    await search.findText('june', signal, 'meaning')

    expect(answer).toStrictEqual({
      ok: true,
      value: new Map([
        ['Beds/Tomatoes.md', [{ text: 'Stake them in June', isMatch: false }]],
        ['Plans/Watering schedule.md', [{ text: 'Water the tomatoes in June', isMatch: false }]],
      ]),
    })
    expect(asked).toMatchObject([
      { query: 'june', mode: SEARCH_MODE.WORDS },
      { query: 'june', mode: SEARCH_MODE.MEANING },
    ])
    expect(asked[0]?.searchId).not.toBe('')
    expect(asked[0]?.searchId).not.toBe(asked[1]?.searchId)
  })

  it('keeps a late word visible and marks the range returned by the core', async () => {
    const text =
      '# Garden\n\nThe marigolds bloom along the fence. The compost is turned every two weeks.'
    const start = text.indexOf('weeks')
    const transport = createCoreTransport({
      search: {
        searchNames: () => ({ matches: [] }),
        searchText: () => ({
          results: [{ path: 'Garden.md', text, matchRanges: [{ start, end: start + 5 }] }],
        }),
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')
    const answer = await search.findText('weeks', new AbortController().signal, 'words')

    expect(answer).toStrictEqual({
      ok: true,
      value: new Map([
        [
          'Garden.md',
          [
            { text: '…', isMatch: false },
            { text: 'turned every two ', isMatch: false },
            { text: 'weeks', isMatch: true },
            { text: '.', isMatch: false },
          ],
        ],
      ]),
    })
  })

  it('cancels the search in the core by its id when the caller stops waiting', async () => {
    const cancelled: string[] = []
    let asked = ''
    const controller = new AbortController()
    const transport = createCoreTransport({
      search: {
        searchNames: () => ({ matches: [] }),
        searchText: (request) => {
          asked = request.searchId
          controller.abort()
          return { results: [] }
        },
        cancelSearch: (request) => {
          cancelled.push(request.searchId)
          return {}
        },
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')

    await search.findText('june', controller.signal, 'words')

    expect(cancelled).toStrictEqual([asked])
  })

  it('cancels both calls of a chat search when the caller stops waiting', async () => {
    const asked: string[] = []
    const cancelled: string[] = []
    const answer = ({ searchId }: { searchId: string }) => {
      asked.push(searchId)
      return {}
    }
    const transport = createCoreTransport({
      search: {
        searchNames: answer,
        searchText: answer,
        cancelSearch: ({ searchId }) => {
          cancelled.push(searchId)
          return {}
        },
      },
    })
    const controller = new AbortController()
    const search = createFileApi(createMobileClients(transport), 'test.history')
    const result = search.findSources!('wolves', controller.signal, 'words', 'chats')
    controller.abort()
    await result
    await vi.waitFor(() => expect(cancelled).toHaveLength(2))
    await vi.waitFor(() => expect([...cancelled].sort()).toEqual([...asked].sort()))
  })

  it('answers the failure of the core as text', async () => {
    const transport = createCoreTransport({
      search: {
        searchNames: () => ({ matches: [] }),
        searchText: () => {
          throw new ConnectError('the index is closed', Code.Internal)
        },
      },
    })
    const search = createFileApi(createMobileClients(transport), 'test.history')

    const answer = await search.findText('june', new AbortController().signal, 'words')

    expect(answer).toStrictEqual({
      ok: false,
      error: 'Numen had an internal error',
    })
  })
})
