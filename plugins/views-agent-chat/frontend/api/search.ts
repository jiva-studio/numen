import { asFailure, asValue, type SearchHit, type SearchHost } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'
import type { ChatHit, ChatSearch } from '../types'
import { t } from '../lib/t'

const LIMIT = 50
const scope = { pluginId: chathistory.PLUGIN_ID, collection: chathistory.COLLECTION }

function readHit(hit: SearchHit, isName: boolean): ChatHit[] {
  const { target, title, text, matchRanges } = hit
  if (target.pluginId !== scope.pluginId || target.collection !== scope.collection) return []
  return [
    {
      chatId: target.groupId,
      title,
      excerpt: isName ? '' : text,
      ranges: matchRanges,
      ...(isName ? {} : { messageId: target.sourceId }),
    },
  ]
}

export function createChatSearch(search: SearchHost | undefined): ChatSearch {
  return async (query) => {
    if (!search) {
      return asFailure({
        error: 'unavailable',
        get message() {
          return t('chat.unavailable')
        },
      })
    }
    const request = { query, kinds: ['plugin'] as const, limit: LIMIT, collectionFilter: scope }
    const [names, text] = await Promise.all([
      search.searchNames(request),
      search.searchText({ ...request, mode: 'hybrid' }),
    ])
    if (!names.ok) return names
    if (!text.ok) return text
    return asValue([
      ...names.value.flatMap((hit) => readHit(hit, true)),
      ...text.value.flatMap((hit) => readHit(hit, false)),
    ])
  }
}
