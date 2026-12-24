import { SEARCH_MODE, WIRE_ERROR_CODE } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause, formatErrorCode } from '@/shared/api/errors'
import type { ChatHit, ChatSearch } from '../lib/chatList'

const LIMIT = 50
type Target = Awaited<ReturnType<MobileClients['search']['searchText']>>['results'][number]['target']

function isChat(target: Target, owner: string): target is NonNullable<Target> {
  return target?.pluginId === owner && target.collection === 'chats'
}

function readMessages(rows: Awaited<ReturnType<MobileClients['search']['searchText']>>['results'], owner: string) {
  const hits: ChatHit[] = []
  for (const { target, title, text: excerpt, matchRanges } of rows) {
    if (isChat(target, owner))
      hits.push({ chatId: target.groupId, messageId: target.sourceId, title, excerpt, ranges: matchRanges })
  }
  return hits
}

export function createChatSearch(search: MobileClients['search'], owner: string): ChatSearch {
  return async (query) => {
    const request = {
      query,
      kinds: ['plugin'],
      collectionFilter: { pluginId: owner, collection: 'chats' },
      limit: LIMIT,
    }
    try {
      const [names, text] = await Promise.all([
        search.searchNames(request),
        search.searchText({ ...request, mode: SEARCH_MODE.HYBRID }),
      ])
      if (text.error !== WIRE_ERROR_CODE.UNSPECIFIED)
        return asFailure({ error: 'searchFailed', message: formatErrorCode(text.error) })
      const hits: ChatHit[] = []
      for (const { target, title, ranges } of names.matches) {
        if (isChat(target, owner))
          hits.push({ chatId: target.groupId, title, excerpt: '', ranges })
      }
      return asValue([...hits, ...readMessages(text.results, owner)])
    } catch (error) {
      return asFailure({ error: 'unavailable', message: formatCallClause(error) })
    }
  }
}
