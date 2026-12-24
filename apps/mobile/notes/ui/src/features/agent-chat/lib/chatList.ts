import type { chathistory } from '@numen/plugin-sdk/contracts'
import { getSearchExcerpt } from '@/entities/file'

export type ChatSort = chathistory.ChatQuery['sort']

export interface ChatListRow {
  readonly id: string
  readonly title: string
  readonly when: string
}

const date = new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeStyle: 'short' })

export function formatChatDate(instant: string): string {
  return date.format(Date.parse(instant))
}

export function getChatRows(
  summaries: readonly chathistory.ChatSummary[],
  sort: ChatSort,
): readonly ChatListRow[] {
  return summaries.map((chat) => ({
    id: chat.chatId,
    title: chat.title,
    when: formatChatDate(chat[sort]),
  }))
}

export function getHitRows(hits: readonly chathistory.ChatHit[], query: string) {
  return hits.map(({ chatId, messageId, title, excerpt }) => {
    const start = excerpt.toLowerCase().indexOf(query.toLowerCase())
    return {
      target: { kind: 'chat' as const, chatId, ...(messageId ? { messageId } : {}) },
      title,
      excerpt: getSearchExcerpt(excerpt, start < 0 ? [] : [{ start, end: start + query.length }]),
    }
  })
}
