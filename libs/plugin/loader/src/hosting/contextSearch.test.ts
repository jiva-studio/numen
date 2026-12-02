/**
 * The search index a plugin reads: the statistics need `index:read`.
 */
import { describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE, type IndexStatsClient } from '@numen/core-client'
import { createPluginParts } from './context'
import { createPluginSearch } from '../pluginSearch'
import { createTestContextHost } from '../testing/contextHost'

const createContext = (permissions: readonly string[]) => {
  const client: IndexStatsClient = {
    getIndexStats: vi.fn(
      async () =>
        ({
          error: WIRE_ERROR_CODE.UNSPECIFIED,
          recipe: 'local|bge-m3|1024',
          model: 'bge-m3',
          dimensions: 1024n,
          chunkCount: 40n,
          vectorCount: 32n,
          sourceCount: 6n,
          extensions: [],
          databaseBytes: 8192n,
          vectorBytes: 4096n,
        }) as unknown as Awaited<ReturnType<IndexStatsClient['getIndexStats']>>,
    ),
  }
  const host = createTestContextHost({ vault: { getSearch: () => createPluginSearch(client) } })
  const context = createPluginParts('md.numen.tools.index.stats', host, {
    id: 'md.numen.tools.index.stats',
    name: 'Index stats',
    version: '1.0.0',
    permissions,
  })
  return { context, client }
}

describe('the search index of a plugin', () => {
  it('reads the statistics of the index with index:read', async () => {
    const { context } = createContext(['index:read'])

    const answer = await context.host.search!.getIndexStats()

    expect(answer.ok && answer.value.vectorCount).toBe(32)
  })

  it('answers permissionDenied without index:read and does not ask the core', async () => {
    const { context, client } = createContext(['vault:read'])

    await expect(context.host.search!.getIndexStats()).resolves.toEqual({
      ok: false,
      error: {
        error: 'permissionDenied',
        message:
          'Plugin "md.numen.tools.index.stats" lacks required permission "index:read" for search.getIndexStats',
      },
    })
    expect(client.getIndexStats).not.toHaveBeenCalled()
  })

  it('is left out where the window has no search index', () => {
    const host = createTestContextHost({})
    const context = createPluginParts('md.numen.tools.index.stats', host, {
      permissions: ['index:read'],
    })

    expect(context.host.search).toBeUndefined()
  })
})
