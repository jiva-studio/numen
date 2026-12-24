/**
 * The two searches of the palette, asked of the core and read into the palette's own types.
 */
import { getCodesByWord, SEARCH_MODE, type SearchModeCode } from '@numen/core-client'
import type { Selector } from '@numen/plugin-host'
import type { WindowClients } from '@/shared/api/clients'
import { mapNoteType, mapRange } from '@/shared/api/wire'
import type { PluginTarget, SearchDeps, SearchMode, SearchResult } from '../lib/types'
import type { JsonObject, JsonValue } from '@/shared/api/json'

const queryModes: Record<SearchModeCode, SearchMode | null> = {
  [SEARCH_MODE.UNSPECIFIED]: null,
  [SEARCH_MODE.HYBRID]: 'hybrid',
  [SEARCH_MODE.WORDS]: 'words',
  [SEARCH_MODE.MEANING]: 'meaning',
  [SEARCH_MODE.NAMES]: 'names',
}

const modes = getCodesByWord<SearchMode, SearchModeCode>(queryModes)
const kinds = ['note', 'file', 'plugin']
type Result = Awaited<ReturnType<WindowClients['search']['searchText']>>['results'][number]
type Name = Awaited<ReturnType<WindowClients['search']['searchNames']>>['matches'][number]
type Target = Result['target']

function readTarget(target: Target, rank: number, isName: boolean): PluginTarget | undefined {
  if (!target?.pluginId || !target.collection) return
  if (!target.groupId || (!isName && !target.sourceId)) return
  return {
    rank,
    pluginId: target.pluginId,
    collection: target.collection,
    groupId: target.groupId,
    ...(isName ? {} : { sourceId: target.sourceId }),
  }
}

const parseSelector = (json: string): Selector | null => {
  try {
    const value: JsonValue = JSON.parse(json)
    return typeof value === 'object' && value !== null && !Array.isArray(value)
      ? (value as JsonObject)
      : null
  } catch {
    return null
  }
}

function readLocation(one: Name | Result, rank: number, isName: boolean) {
  const source = readTarget(one.target, rank, isName)
  if (one.target && !source) return undefined
  return {
    title: source ? one.title : (one.note?.title ?? ''),
    ...(source ? { source } : {}),
    type: mapNoteType(one.type),
    ...(one.tabKind ? { tabKind: one.tabKind } : {}),
  }
}

function readPassage(one: Result, rank: number): SearchResult[] {
  const location = readLocation(one, rank, false)
  if (!location) return []
  const start = one.byteRange?.start ?? 0
  return [{
    ...location,
    path: one.path,
    isNote: one.note !== undefined,
    selector: parseSelector(one.selector),
    text: one.text,
    start,
    length: (one.byteRange?.end ?? 0) - start,
    matchLine: one.matchLine,
    matchRanges: one.matchRanges.map(mapRange),
  }]
}

/** The searches of the palette over `search`. */
export const createSearchCore = (search: WindowClients['search']): SearchDeps => {
  const askCancellable = async <T>(
    signal: AbortSignal | undefined,
    ask: (searchId: string, options: { signal?: AbortSignal }) => Promise<T>,
  ): Promise<T> => {
    if (!signal) return ask('', {})
    const searchId = crypto.randomUUID()
    // An aborted fetch does not end the call in the core, so the abort cancels it by its id.
    const cancel = () => {
      search.cancelSearch({ searchId }).catch(() => undefined)
    }
    signal.addEventListener('abort', cancel, { once: true })
    try {
      return await ask(searchId, { signal })
    } finally {
      signal.removeEventListener('abort', cancel)
    }
  }

  return {
    searchNames: async (query, limit, signal, includePlugins = false) => {
      const scope = includePlugins ? { kinds } : {}
      const answer = await askCancellable(signal, (searchId, options) =>
        search.searchNames({ query, limit, searchId, ...scope }, options),
      )
      return answer.matches.flatMap((one, rank) => {
        const location = readLocation(one, rank, true)
        if (!location) return []
        return [{
          ...location,
          path: one.note?.path ?? '',
          heading: one.heading?.text ?? '',
          line: one.heading?.line ?? -1,
          at: one.ranges.map(mapRange),
        }]
      })
    },
    search: async (query, mode, limit, signal) => {
      const answer = await askCancellable(signal, (searchId, options) =>
        search.searchText({ query, limit, mode: modes[mode], searchId, kinds }, options),
      )
      return answer.results.flatMap(readPassage)
    },
  }
}
