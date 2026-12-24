import { SEARCH_MODE } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'
import type { FileApi, SearchExcerpt } from '../lib/file'
import { getSearchExcerpt } from '../lib/searchExcerpt'

/** How many hits a search asks for; a file with several hits takes several of them. */
const HIT_LIMIT = 50

/** The search of the vault over `search`: by the words typed, and by their meaning too while semantic search is on. */
export function createFindText(search: MobileClients['search']): FileApi['findText'] {
  return async (query, signal, mode) => {
    const searchId = crypto.randomUUID()
    // An aborted fetch does not end the call in the core, so the abort cancels it by its id.
    const cancel = () => {
      search.cancelSearch({ searchId }).catch(() => undefined)
    }
    signal.addEventListener('abort', cancel, { once: true })
    try {
      const answer = await search.searchText(
        {
          query,
          limit: HIT_LIMIT,
          mode: mode === 'words' ? SEARCH_MODE.WORDS : SEARCH_MODE.MEANING,
          searchId,
        },
        { signal },
      )
      const excerpts = new Map<string, SearchExcerpt>()
      for (const result of answer.results) {
        if (excerpts.get(result.path)?.length) continue
        excerpts.set(
          result.path,
          getSearchExcerpt(result.text, mode === 'words' ? result.matchRanges : []),
        )
      }
      return asValue(excerpts)
    } catch (error) {
      return asFailure(formatCallClause(error))
    } finally {
      signal.removeEventListener('abort', cancel)
    }
  }
}
