import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Failure, Result } from '@numen/result'
import { chataddress } from '@numen/plugin-sdk/contracts'
import { getDateLocale } from '@numen/ui'
import { getSearchExcerpt, type CollectionHit } from '@/entities/file'

export type ChatSort = chathistory.ChatQuery['sort']

export interface ChatHit {
  readonly chatId: string
  readonly messageId?: string
  readonly title: string
  readonly excerpt: string
  readonly ranges: readonly { readonly start: number; readonly end: number }[]
}

export type ChatSearch = (
  query: string,
  signal: AbortSignal,
) => Promise<Result<readonly ChatHit[], Failure>>

export interface ChatListRow {
  readonly id: string
  readonly title: string
  readonly when: string
}

export function formatChatDate(instant: string): string {
  return new Intl.DateTimeFormat(getDateLocale(), { dateStyle: 'medium', timeStyle: 'short' }).format(
    Date.parse(instant),
  )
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

export function getChatMatches(hits: readonly CollectionHit[]) {
  return hits.flatMap((hit) => {
    if (hit.collection !== 'chats') return []
    const address = hit.sourceId !== hit.groupId ? hit.groupId + '/' + hit.sourceId : hit.groupId
    const target = chataddress.parse('numen://chat/' + address)
    if (target.kind !== 'chat') return []
    const when = Number.isFinite(Date.parse(hit.at)) ? formatChatDate(hit.at) : ''
    return [{ target, title: hit.title, when, excerpt: hit.excerpt }]
  })
}
