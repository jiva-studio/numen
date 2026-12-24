import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Failure, Result } from '@numen/result'
import { getSearchExcerpt } from '@/entities/file'

export type ChatSort = chathistory.ChatQuery['sort']

export interface ChatHit {
  readonly chatId: string
  readonly messageId?: string
  readonly title: string
  readonly excerpt: string
  readonly ranges: readonly { readonly start: number; readonly end: number }[]
}

export type ChatSearch = (query: string, groupId?: string) => Promise<Result<readonly ChatHit[], Failure>>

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

export function getHitRows(hits: readonly ChatHit[]) {
  return hits.map(({ chatId, messageId, title, excerpt, ranges }) => {
    return {
      target: { kind: 'chat' as const, chatId, ...(messageId ? { messageId } : {}) },
      title,
      excerpt: getSearchExcerpt(excerpt, ranges),
    }
  })
}
