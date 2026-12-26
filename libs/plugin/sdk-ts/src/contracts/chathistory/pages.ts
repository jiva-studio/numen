import { asValue } from '@numen/result'
import type { ChatHistoryApi } from './client'
import type * as chathistory from './types'

const PAGE_SIZE = 20
const MAX_PAGE_SIZE = 100

/** Adds the next page to the rows already loaded. A chat in both is listed once, where the next page has it. */
export function appendChats(
  loaded: chathistory.ChatPage,
  next: chathistory.ChatPage,
): chathistory.ChatPage {
  const added = new Set(next.chats.map((chat) => chat.chatId))
  return {
    ...next,
    chats: [...loaded.chats.filter((chat) => !added.has(chat.chatId)), ...next.chats],
  }
}

/**
 * Reads the list from its start until it holds at least `count` rows or ends. The revision is the one of the first
 * page, so a change made while the later pages were read is read again.
 */
export async function readChats(
  history: Pick<ChatHistoryApi, 'listChats'>,
  query: Omit<chathistory.ChatQuery, 'cursor' | 'limit'>,
  count: number,
) {
  const read = (cursor: string, left: number) =>
    history.listChats({
      ...query,
      cursor,
      ...(left > PAGE_SIZE ? { limit: Math.min(left, MAX_PAGE_SIZE) } : {}),
    })
  const first = await read('', count)
  if (!first.ok) return first
  let page = first.value
  while (page.nextCursor && page.chats.length < count) {
    const next = await read(page.nextCursor, count - page.chats.length)
    if (!next.ok) return next
    page = appendChats(page, next.value)
  }
  return asValue({ ...page, revision: first.value.revision })
}
