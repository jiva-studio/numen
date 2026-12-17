import { SEARCH_MODE } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import type { TextSearch } from '../lib/file'

/** How many hits a search asks for; a file with several hits takes several of them. */
const HIT_LIMIT = 50

/** The search of the text of the vault over `search`, by the words typed. */
export function createTextSearch(search: MobileClients['search']): TextSearch {
  return {
    async findText(query, signal) {
      const searchId = crypto.randomUUID()
      // An aborted fetch does not end the call in the core, so the abort cancels it by its id.
      const cancel = () => {
        search.cancelSearch({ searchId }).catch(() => undefined)
      }
      signal.addEventListener('abort', cancel, { once: true })
      try {
        const answer = await search.searchText(
          { query, limit: HIT_LIMIT, mode: SEARCH_MODE.WORDS, searchId },
          { signal },
        )
        return asValue([...new Set(answer.results.map((result) => result.path))])
      } catch (error) {
        return asFailure(formatError(error))
      } finally {
        signal.removeEventListener('abort', cancel)
      }
    },
  }
}
