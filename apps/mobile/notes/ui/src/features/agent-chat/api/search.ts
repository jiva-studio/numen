import { SEARCH_MODE, WIRE_ERROR_CODE } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause, formatErrorCode } from '@/shared/api/errors'
import type { ChatHit, ChatSearch } from '../lib/chatList'

const LIMIT = 50
type Target = Awaited<ReturnType<MobileClients['search']['searchText']>>['results'][number]['target']

function isChat(target: Target): target is NonNullable<Target> {
  return target?.pluginId === 'md.numen.agents.chat.history' && target.collection === 'chats'
}

export function createChatSearch(search: MobileClients['search']): ChatSearch {
  return async (query, groupId) => {
    const request = { query, kinds: ['chat'], limit: LIMIT }
    try {
      const [names, text] = await Promise.all([
        groupId ? undefined : search.searchNames(request),
        search.searchText({ ...request, groupId: groupId ?? '', mode: SEARCH_MODE.HYBRID }),
      ])
      if (text.error !== WIRE_ERROR_CODE.UNSPECIFIED)
        return asFailure({ error: 'searchFailed', message: formatErrorCode(text.error) })
      const hits: ChatHit[] = []
      for (const { target, title } of names?.matches ?? []) {
        if (isChat(target))
          hits.push({ chatId: target.groupId, title, excerpt: '', ranges: [] })
      }
      for (const { target, title, text: excerpt, matchRanges } of text.results) {
        if (isChat(target))
          hits.push({ chatId: target.groupId, messageId: target.sourceId, title, excerpt, ranges: matchRanges })
      }
      return asValue(hits)
    } catch (error) {
      return asFailure({ error: 'unavailable', message: formatCallClause(error) })
    }
  }
}
