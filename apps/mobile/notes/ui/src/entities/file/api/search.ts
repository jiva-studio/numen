import { SEARCH_MODE } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'
import type {
  CollectionHit,
  FileApi,
  SearchExcerpt,
  SearchScope,
  TextSearchMode,
} from '../lib/file'
import { getSearchExcerpt } from '../lib/searchExcerpt'

/** How many hits a search asks for; a file with several hits takes several of them. */
const HIT_LIMIT = 50

/** The search of the vault over `search`: by the words typed, and by their meaning too while semantic search is on. */
export function createFindText(search: MobileClients['search']): FileApi['findText'] {
  const find = createScopedFind(search, ['note', 'file'])
  return async (query, signal, mode) => {
    const result = await find(query, signal, mode, 'all')
    return result.ok ? asValue(result.value.files) : result
  }
}

const KINDS: Record<SearchScope, string[]> = {
  notes: ['note'],
  files: ['file'],
  chats: ['plugin'],
  all: ['note', 'file', 'plugin'],
}

type Collection = { readonly pluginId: string; readonly collection: string }

function isFrom(target: Collection, chats: Collection | undefined): boolean {
  return target.pluginId === chats?.pluginId && target.collection === chats.collection
}

function getCollection(kinds: readonly string[], chats: Collection | undefined) {
  return kinds.includes('plugin') ? chats : undefined
}

type ResultRow = Awaited<ReturnType<MobileClients['search']['searchText']>>['results'][number]

function getSourceHits(
  results: readonly ResultRow[],
  mode: TextSearchMode,
  kinds: readonly string[],
  chats: Collection | undefined,
) {
  const collection = getCollection(kinds, chats)
  const files = new Map<string, SearchExcerpt>()
  const collections: CollectionHit[] = []
  for (const result of results) {
    const target = result.target
    const excerpt = getSearchExcerpt(result.text, mode === 'words' ? result.matchRanges : [])
    if (target) {
      if (!result.path && isFrom(target, collection)) {
        collections.push({
          pluginId: target.pluginId,
          collection: target.collection,
          groupId: target.groupId,
          sourceId: target.sourceId,
          title: result.title,
          at: target.at,
          excerpt,
        })
      }
      continue
    }
    if (result.path && !files.get(result.path)?.length && kinds.some((kind) => kind !== 'plugin'))
      files.set(result.path, excerpt)
  }
  return { files, collections }
}

/** The search of the sources of the vault, where the chats are those of the plugin `chatHistory`. */
export function createFindSources(
  search: MobileClients['search'],
  chatHistory: string,
): NonNullable<FileApi['findSources']> {
  return createScopedFind(search, KINDS.all, { pluginId: chatHistory, collection: 'chats' })
}

function createScopedFind(
  search: MobileClients['search'],
  allKinds: string[],
  chats?: Collection,
): NonNullable<FileApi['findSources']> {
  return async (query, signal, mode, scope) => {
    const kinds = scope === 'all' ? allKinds : KINDS[scope]
    const collectionFilter = getCollection(kinds, chats)
    const searchId = crypto.randomUUID()
    const nameSearchId =
      mode === 'words' && kinds.includes('plugin') ? crypto.randomUUID() : undefined
    // An aborted fetch does not end the call in the core, so the abort cancels it by its id.
    const cancel = () => {
      search.cancelSearch({ searchId }).catch(() => undefined)
      if (nameSearchId) search.cancelSearch({ searchId: nameSearchId }).catch(() => undefined)
    }
    signal.addEventListener('abort', cancel, { once: true })
    try {
      const [answer, names] = await Promise.all([
        search.searchText(
          {
            query,
            limit: HIT_LIMIT,
            mode: mode === 'words' ? SEARCH_MODE.WORDS : SEARCH_MODE.MEANING,
            searchId,
            kinds,
            collectionFilter,
            resultsPerSource: scope === 'chats' ? HIT_LIMIT : 0,
          },
          { signal },
        ),
        nameSearchId
          ? search.searchNames(
              {
                query,
                kinds: ['plugin'],
                collectionFilter,
                limit: HIT_LIMIT,
                searchId: nameSearchId,
              },
              { signal },
            )
          : undefined,
      ])
      const hits = getSourceHits(answer.results, mode, kinds, chats)
      if (names) addTitles(hits.collections, names.matches, chats)
      return asValue(hits)
    } catch (error) {
      return asFailure(formatCallClause(error))
    } finally {
      signal.removeEventListener('abort', cancel)
    }
  }
}

type NameRow = Awaited<ReturnType<MobileClients['search']['searchNames']>>['matches'][number]

function addTitles(
  collections: CollectionHit[],
  names: readonly NameRow[],
  chats: Collection | undefined,
): void {
  for (const { target, title } of names) {
    if (!target || !isFrom(target, chats)) continue
    collections.push({
      pluginId: target.pluginId,
      collection: target.collection,
      groupId: target.groupId,
      sourceId: target.sourceId,
      title,
      at: target.at,
      excerpt: [],
    })
  }
}
