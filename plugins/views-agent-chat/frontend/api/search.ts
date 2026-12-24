import { asFailure, asValue, type SearchHost } from '@numen/plugin-sdk'
import type { ChatHit, ChatSearch } from '../types'
import { WORDS } from '../words'

const LIMIT = 50

export function createChatSearch(search: SearchHost | undefined): ChatSearch {
  return async (query) => {
    if (!search) return asFailure({ error: 'unavailable', message: WORDS.chatUnavailable })
    const request = { query, kinds: ['chat'] as const, limit: LIMIT }
    const [names, text] = await Promise.all([
      search.searchNames(request),
      search.searchText({ ...request, mode: 'hybrid' }),
    ])
    if (!names.ok) return names
    if (!text.ok) return text
    const hits: ChatHit[] = []
    for (const { target, title, matchRanges } of names.value) {
      if (target?.pluginId === 'md.numen.agents.chat.history' && target.collection === 'chats')
        hits.push({ chatId: target.groupId, title, excerpt: '', ranges: matchRanges })
    }
    for (const { target, title, text: excerpt, matchRanges } of text.value) {
      if (target?.pluginId === 'md.numen.agents.chat.history' && target.collection === 'chats')
        hits.push({ chatId: target.groupId, messageId: target.sourceId, title, excerpt, ranges: matchRanges })
    }
    return asValue(hits)
  }
}
