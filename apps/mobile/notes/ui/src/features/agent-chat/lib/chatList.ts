import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Result } from '@numen/result'
import type { ChatTarget } from './replyLinks'

export type ChatSort = chathistory.ChatQuery['sort']
export type SearchMode = 'both' | 'words' | 'meaning'

export interface ChatListRow {
  readonly id: string
  readonly title: string
  readonly when: string
}

export interface ChatHit {
  readonly target: ChatTarget
  readonly title: string
  readonly at: string
  readonly excerpt: string
}

export interface ChatSearch {
  search(query: string, mode: SearchMode): Promise<Result<readonly ChatHit[], string>>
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
  return hits.map(({ target, title, at, excerpt }) => ({
    target,
    title,
    when: formatChatDate(at),
    excerpt,
  }))
}
