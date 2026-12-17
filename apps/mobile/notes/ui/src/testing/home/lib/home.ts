import type { Hue, RowKind } from '@numen/mobile-ui'

/** One file of a vault as the home screen lists it: a note with its prose, or another file. */
export interface HomeItem {
  readonly path: string
  readonly title: string
  readonly folder: string
  readonly kind: RowKind
  readonly isAbsent?: boolean
  readonly body?: string
}

/** A vault as the home screen draws it: its name, its avatar and its files. */
export interface HomeVault {
  readonly id: string
  readonly name: string
  readonly initial: string
  readonly hue: Hue
  readonly items: readonly HomeItem[]
}

/** Notes an agent's answer groups under a name. */
export interface TurnGroup {
  readonly name: string
  readonly paths: readonly string[]
}

/** What the agent answers: plain text, a thing it did, or notes in groups. */
export interface Reply {
  readonly text: string
  readonly action?: string
  readonly path?: string
  readonly groups?: readonly TurnGroup[]
}

/** One turn of a chat: the person's message, or the agent's reply. */
export interface ChatTurn extends Reply {
  readonly isMine: boolean
  readonly isUndone?: boolean
}

/** A conversation with the agent. */
export interface HomeChat {
  readonly id: string
  readonly title: string
  readonly when: string
  readonly turns: readonly ChatTurn[]
}

/** Asks the agent and resolves to its reply. */
export type Ask = (text: string) => Promise<Reply>

/** What is open over the views: a note, or a chat. */
export type HomePage =
  { readonly kind: 'note'; readonly path: string } | { readonly kind: 'chat'; readonly id: string }

/** The files of a vault whose title holds the query, by title. */
export function findItems(items: readonly HomeItem[], query: string): readonly HomeItem[] {
  const words = query.trim().toLowerCase()
  return items
    .filter((item) => item.title.toLowerCase().includes(words))
    .sort((first, second) => first.title.localeCompare(second.title))
}

/** The quiet line under a file: its folder, its kind when it is no note, and whether it is on the phone. */
export function getItemMeta(item: HomeItem, vaultName: string, absentWord: string): string {
  const parts = [item.folder || vaultName]
  const extension = item.kind === 'text' ? '' : (item.path.split('.').pop() ?? '')
  if (extension) parts.push(extension.toUpperCase())
  if (item.isAbsent) parts.push(absentWord)
  return parts.join(' · ')
}

/** The text a chat is shown by: the last thing the agent did, or the last thing said. */
export function getChatPreview(chat: HomeChat): string {
  const last = chat.turns.at(-1)
  return last?.action || last?.text || ''
}

/** The title of a chat opened by a message: the message, cut to fit one row. */
export function getChatTitle(text: string): string {
  return text.length > 34 ? `${text.slice(0, 32)}…` : text
}
