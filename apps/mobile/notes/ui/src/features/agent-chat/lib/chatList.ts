import type { chathistory } from '@numen/plugin-sdk/contracts'
import { chataddress } from '@numen/plugin-sdk/contracts'
import { getDateLocale } from '@numen/ui'
import type { CollectionHit } from '@/entities/file'
import { createShortDateFormats, formatShortDate } from '@/shared/lib/shortDate'

export type ChatSort = chathistory.ChatQuery['sort']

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
  now: number,
): readonly ChatListRow[] {
  const dateFormats = createShortDateFormats(getDateLocale())
  return summaries.map((chat) => ({
    id: chat.chatId,
    title: chat.title,
    when: formatShortDate(Date.parse(chat[sort]), now, dateFormats),
  }))
}

/** The chats a search found: first those whose title matches, then the messages that do. */
export function getChatMatches(hits: readonly CollectionHit[]) {
  const isTitle = (hit: CollectionHit): boolean => hit.sourceId === hit.groupId
  const ordered = [...hits.filter(isTitle), ...hits.filter((hit) => !isTitle(hit))]
  return ordered.flatMap((hit) => {
    if (hit.collection !== 'chats') return []
    const address = hit.sourceId !== hit.groupId ? hit.groupId + '/' + hit.sourceId : hit.groupId
    const target = chataddress.parse('numen://chat/' + address)
    if (target.kind !== 'chat') return []
    const when = Number.isFinite(Date.parse(hit.at)) ? formatChatDate(hit.at) : ''
    return [{ target, title: hit.title, when, excerpt: hit.excerpt }]
  })
}
