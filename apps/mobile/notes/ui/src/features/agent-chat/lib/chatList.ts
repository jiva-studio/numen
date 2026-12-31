import type { chathistory } from '@numen/plugin-sdk/contracts'
import { chataddress } from '@numen/plugin-sdk/contracts'
import { getDateLocale } from '@numen/ui'
import type { CollectionHit } from '@/entities/file'

export interface ChatListRow {
  readonly id: string
  readonly title: string
}

export interface ChatDay {
  readonly start: number
  readonly name: string
  readonly rows: readonly ChatListRow[]
}

export function formatChatDate(instant: string): string {
  return new Intl.DateTimeFormat(getDateLocale(), { dateStyle: 'medium', timeStyle: 'short' }).format(
    Date.parse(instant),
  )
}

function getDayName(start: number, now: number, locale: string): string {
  const today = new Date(now)
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1)
  const isToday = start === today.setHours(0, 0, 0, 0)
  if (isToday || start === yesterday.getTime()) {
    const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
    const name = relative.format(isToday ? 0 : -1, 'day')
    return name.charAt(0).toLocaleUpperCase(locale) + name.slice(1)
  }
  return new Intl.DateTimeFormat(locale, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    ...(new Date(start).getFullYear() === today.getFullYear() ? {} : { year: 'numeric' }),
  }).format(start)
}

/** The loaded pages in message order, with one heading for each local day. */
export function getChatDays(
  summaries: readonly chathistory.ChatSummary[],
  now: number,
  locale: string,
): readonly ChatDay[] {
  const days = new Map<number, ChatListRow[]>()
  for (const { chatId, title, lastMessageAt } of summaries) {
    const start = new Date(lastMessageAt).setHours(0, 0, 0, 0)
    const rows = days.get(start) ?? []
    rows.push({ id: chatId, title })
    days.set(start, rows)
  }
  return [...days].map(([start, rows]) => ({ start, name: getDayName(start, now, locale), rows }))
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
