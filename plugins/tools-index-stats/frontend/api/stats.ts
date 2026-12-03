/**
 * The statistics of the search index, read through the search index the host lends the plugin.
 */
import type { Failure, IndexStats, Result, SearchHost } from '@numen/plugin-sdk'

/** What the model reads of the host. */
export interface StatsApi {
  /** Reads what the search index holds now. */
  get(): Promise<Result<IndexStats, Failure>>
}

const NO_INDEX: Result<IndexStats, Failure> = {
  ok: false,
  error: { error: 'unavailable', message: 'the window has no search index' },
}

/** The reads over the search index of the host; each fails where the window has none. */
export function createStatsApi(search: SearchHost | undefined): StatsApi {
  return { get: () => (search ? search.getIndexStats() : Promise.resolve(NO_INDEX)) }
}
