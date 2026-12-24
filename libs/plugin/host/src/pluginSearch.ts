/**
 * The search index of the vault a window shows, read by plugins over SearchService.
 */
import { SEARCH_MODE, WIRE_ERROR_CODE, type IndexStatsClient } from '@numen/core-client'
import type { SearchHit, SearchHost } from '@numen/plugin-sdk'
import { asFailure, asValue } from '@numen/result'

const modes = {
  words: SEARCH_MODE.WORDS,
  meaning: SEARCH_MODE.MEANING,
  hybrid: SEARCH_MODE.HYBRID,
}

function readHit({ target, title, text, matchRanges }: SearchHit): SearchHit {
  return {
    target: {
      pluginId: target.pluginId,
      collection: target.collection,
      groupId: target.groupId,
      sourceId: target.sourceId,
    },
    title,
    text,
    matchRanges: matchRanges.map(({ start, end }) => ({ start, end })),
  }
}

function readError(error: unknown) {
  return asFailure({
    error: 'searchFailed',
    message: error instanceof Error ? error.message : String(error),
  })
}

/** The search index a plugin reads, over the client of the window. */
export const createPluginSearch = (client: IndexStatsClient): SearchHost => ({
  searchNames: async ({ query, kinds, limit, collectionFilter }) => {
    try {
      const answer = await client.searchNames({
        query,
        kinds: [...kinds],
        limit,
        ...(collectionFilter ? { collectionFilter } : {}),
      })
      return asValue(
        answer.matches.flatMap(({ target, title, ranges }) =>
          target ? [readHit({ target, title, text: title, matchRanges: ranges })] : [],
        ),
      )
    } catch (error) {
      return readError(error)
    }
  },
  searchText: async ({ query, kinds, limit, mode, groupId, collectionFilter }) => {
    try {
      const answer = await client.searchText({
        query,
        kinds: [...kinds],
        limit,
        mode: modes[mode],
        groupId: groupId ?? '',
        ...(collectionFilter ? { collectionFilter } : {}),
      })
      return asValue(
        answer.results.flatMap(({ target, title, text, matchRanges }) =>
          target ? [readHit({ target, title, text, matchRanges })] : [],
        ),
      )
    } catch (error) {
      return readError(error)
    }
  },
  getIndexStats: () => readIndexStats(client),
})

async function readIndexStats(client: IndexStatsClient): ReturnType<SearchHost['getIndexStats']> {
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
}
