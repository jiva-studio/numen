import { shallowRef, type ShallowRef } from 'vue'
import { asValue, type Result } from '@numen/result'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'
import type { SearchSettingsApi } from '../api/searchSettings'
import type { IndexState, SemanticSearch } from '../lib/semanticSearch'

/**
 * What the search settings showed last: the plugin of semantic search, null on a phone without one, and the state of
 * the index of the open vault. Each is undefined while it was not read.
 */
export interface SearchState {
  readonly search: KnownValue<SemanticSearch | null | undefined>
  readonly index: ShallowRef<IndexState | undefined>
}

export const createSearchState = (): SearchState => ({
  search: createKnownValue<SemanticSearch | null | undefined>(undefined),
  index: shallowRef(),
})

/** Reads whether semantic search is on into the state. */
export const readSearch = (
  state: SearchState,
  api: Pick<SearchSettingsApi, 'read'>,
): Promise<Result<SemanticSearch | null | undefined, string>> =>
  state.search.update(async () => asValue((await api.read()) ?? null))
