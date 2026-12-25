import { describe, expect, it, vi } from 'vitest'
import { SEARCH_MODE, WIRE_ERROR_CODE, type IndexStatsClient } from '@numen/core-client'
import { createPluginSearch } from './pluginSearch'

type Answer = Awaited<ReturnType<IndexStatsClient['getIndexStats']>>

const createClient = (answer: Partial<Answer>): IndexStatsClient => ({
  searchNames: vi.fn(),
  searchText: vi.fn(),
  getIndexStats: async () => answer as Answer,
})

describe('the search index a plugin reads', () => {
  it('passes the collection to both searches and preserves the source of each match', async () => {
    const client = createClient({})
    const search = createPluginSearch(client)
    const collection = { pluginId: 'md.numen.example', collection: 'records' }
    const collectionFilter = { ...collection, onlyGroupId: 'field' }
    const request = { query: 'heron', kinds: ['plugin'], limit: 5, collectionFilter }
    const target = { ...collection, groupId: 'field', sourceId: 'page' }
    const title = 'Field guide'
    const ranges = [{ start: 0, end: 5 }]
    const names = { matches: [{ target, title, ranges }] }
    const text = { results: [{ target, title, text: 'heron', matchRanges: ranges }] }
    vi.mocked(client.searchNames).mockResolvedValue(
      names as Awaited<ReturnType<IndexStatsClient['searchNames']>>,
    )
    vi.mocked(client.searchText).mockResolvedValue(
      text as Awaited<ReturnType<IndexStatsClient['searchText']>>,
    )
    expect(await search.searchNames(request)).toEqual({
      ok: true,
      value: [{ target, title, text: title, matchRanges: ranges }],
    })
    expect(await search.searchText({ ...request, mode: 'hybrid' })).toEqual({
      ok: true,
      value: [{ target, title, text: 'heron', matchRanges: ranges }],
    })
    expect(client.searchNames).toHaveBeenCalledWith(request)
    expect(client.searchText).toHaveBeenCalledWith({
      ...request,
      mode: SEARCH_MODE.HYBRID,
    })
  })

  it('reads the statistics of the index as numbers', async () => {
    const search = createPluginSearch(
      createClient({
        error: WIRE_ERROR_CODE.UNSPECIFIED,
        recipe: 'local|bge-m3|1024',
        model: 'bge-m3',
        dimensions: 1024n,
        chunkCount: 13100n,
        vectorCount: 12480n,
        sourceCount: 84n,
        extensions: [
          { extension: 'md', sourceCount: 70n, chunkCount: 4100n },
          { extension: 'pdf', sourceCount: 9n, chunkCount: 7000n },
        ] as Answer['extensions'],
        databaseBytes: 73400320n,
        vectorBytes: 52428800n,
      }),
    )

    expect(await search.getIndexStats()).toStrictEqual({
      ok: true,
      value: {
        recipe: 'local|bge-m3|1024',
        model: 'bge-m3',
        dimensions: 1024,
        chunkCount: 13100,
        vectorCount: 12480,
        sourceCount: 84,
        extensions: [
          { extension: 'md', sourceCount: 70, chunkCount: 4100 },
          { extension: 'pdf', sourceCount: 9, chunkCount: 7000 },
        ],
        databaseBytes: 73400320,
        vectorBytes: 52428800,
      },
    })
  })

  it('answers noVault for a window that shows no vault and noModel without a model', async () => {
    const noVault = await createPluginSearch(
      createClient({ error: WIRE_ERROR_CODE.NO_VAULT }),
    ).getIndexStats()
    const noModel = await createPluginSearch(
      createClient({ error: WIRE_ERROR_CODE.NO_SEARCH_SOURCE }),
    ).getIndexStats()

    expect(noVault.ok ? undefined : noVault.error.error).toBe('noVault')
    expect(noModel.ok ? undefined : noModel.error.error).toBe('noModel')
  })
})
