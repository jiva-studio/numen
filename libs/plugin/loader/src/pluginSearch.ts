/**
 * The search index of the vault a window shows, read by plugins over SearchService.
 */
import { WIRE_ERROR_CODE, type IndexStatsClient } from '@numen/core-client'
import type { SearchHost } from '@numen/plugin-sdk'
import { asFailure, asValue } from '@numen/result'

/** The search index a plugin reads, over the client of the window. */
export const createPluginSearch = (client: IndexStatsClient): SearchHost => ({
  getIndexStats: async () => {
    const answer = await client.getIndexStats({})
    switch (answer.error) {
      case WIRE_ERROR_CODE.UNSPECIFIED:
        return asValue({
          recipe: answer.recipe,
          model: answer.model,
          dimensions: Number(answer.dimensions),
          chunkCount: Number(answer.chunkCount),
          vectorCount: Number(answer.vectorCount),
          sourceCount: Number(answer.sourceCount),
          extensions: answer.extensions.map((one) => ({
            extension: one.extension,
            sourceCount: Number(one.sourceCount),
            chunkCount: Number(one.chunkCount),
          })),
          databaseBytes: Number(answer.databaseBytes),
          vectorBytes: Number(answer.vectorBytes),
        })
      case WIRE_ERROR_CODE.NO_VAULT:
        return asFailure({ error: 'noVault', message: 'the window shows no vault' })
      default:
        return asFailure({ error: 'noModel', message: 'no embedding model is installed' })
    }
  },
})
