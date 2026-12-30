import { getRenamedPath, type VaultChangeEvent } from '@numen/plugin-host'
import { getLanguage } from '@numen/ui'
import { createVaultFile, type VaultFile } from '@/entities/file'
import type { AgentScreenContext, Chat, ChatTarget } from '@/features/agent-chat'

/**
 * What is open over the views: a note, a recording, a chat, the tab of a plugin, or a page of the settings. `origin` is what was on the screen when the
 * chat was opened from an answer.
 */
export type HomePage =
  | { readonly kind: 'note'; readonly path: string }
  | { readonly kind: 'recording'; readonly path: string; readonly title: string }
  | {
      readonly kind: 'chat'
      readonly id: string
      readonly target?: ChatTarget
      readonly origin?: AgentScreenContext | undefined
    }
  | { readonly kind: 'tab'; readonly tab: string }
  | { readonly kind: 'sync'; readonly page: string }

function getPageId(page: HomePage): string {
  if (page.kind === 'chat') return page.id
  if (page.kind === 'tab') return page.tab
  return page.kind === 'sync' ? page.page : page.path
}

/** Names what is on the screen: the view, and the page open over it. */
export const getPlace = (view: string, page: HomePage | null): string =>
  page ? [view, page.kind, getPageId(page)].join(' ') : view

export const isSamePage = (one: HomePage, other: HomePage): boolean =>
  one.kind === other.kind && getPageId(one) === getPageId(other)

/** What a message tells the agent of the screen: the page open over the views, else the note in the center of Plex. */
export function getAgentScreen(
  view: string,
  page: HomePage | null,
  plexPath: string | null,
): AgentScreenContext | undefined {
  if (page?.kind === 'note') return { kind: 'note', notePath: page.path }
  if (page?.kind === 'recording') return { kind: 'recording', filePath: page.path }
  if (page?.kind === 'chat') return page.origin
  if (view === 'plex' && page === null && plexPath) return { kind: 'plex', notePath: plexPath }
  return undefined
}

/** Returns the page with the new path of each file the event renamed. */
export function renamePage(page: HomePage, { renamed = [] }: VaultChangeEvent): HomePage {
  const getPath = (path: string): string => getRenamedPath(renamed, path) || path
  if (page.kind === 'note') return { ...page, path: getPath(page.path) }
  if (page.kind === 'recording') {
    const path = getPath(page.path)
    return path === page.path
      ? page
      : { ...page, path, title: createVaultFile(path, false, false).title }
  }
  if (page.kind !== 'chat' || !page.origin) return page
  const { origin } = page
  return {
    ...page,
    origin:
      origin.kind === 'recording'
        ? { ...origin, filePath: getPath(origin.filePath) }
        : { ...origin, notePath: getPath(origin.notePath) },
  }
}

/** The words of the quiet line under a file that is not on the phone, or is coming to it. */
export interface MarkWords {
  readonly absent: string
  readonly downloading: string
}

/** Exact titles come first, then the core's ranked results, then the remaining title matches. */
export function findItems(
  items: readonly VaultFile[],
  query: string,
  textHits: ReadonlyMap<string, unknown>,
  titleLimit?: number,
): readonly VaultFile[] {
  const words = query.trim().toLowerCase()
  const byTitle = items
    .filter((item) => item.title.toLowerCase().includes(words))
    .sort((first, second) => first.title.localeCompare(second.title, getLanguage()))
  if (!words) return byTitle.slice(0, titleLimit)

  const filesByPath = new Map(items.map((item) => [item.path, item]))
  const exact = byTitle.filter((item) => item.title.toLowerCase() === words)
  const ranked = new Map(exact.map((item) => [item.path, item]))
  for (const path of textHits.keys()) {
    const item = filesByPath.get(path)
    if (item) ranked.set(path, item)
  }
  for (const item of byTitle.slice(0, titleLimit)) ranked.set(item.path, item)
  return [...ranked.values()]
}

/**
 * The quiet line under a file: its folder (nothing at the top of the vault), its kind when it is no note, and whether it is on the phone or is
 * being downloaded.
 */
export function getItemMeta(item: VaultFile, words: MarkWords, isDownloading: boolean): string {
  const parts = item.folder ? [item.folder] : []
  const name = item.path.slice(item.path.lastIndexOf('/') + 1)
  const dot = name.lastIndexOf('.')
  if (!item.isNote && dot > 0) parts.push(name.slice(dot + 1).toUpperCase())
  if (isDownloading) parts.push(words.downloading)
  else if (item.isAbsent) parts.push(words.absent)
  return parts.join(' · ')
}

/** The files at `paths` in that order, those the vault still has. */
export function findRecent(
  items: readonly VaultFile[],
  paths: readonly string[],
): readonly VaultFile[] {
  return paths.flatMap((path) => items.filter((item) => item.path === path))
}

/** The file of the note a page shows, and nothing for a page of another kind. */
export function findPageFile(files: readonly VaultFile[], page: HomePage | null): VaultFile | null {
  if (page?.kind !== 'note') return null
  return files.find((file) => file.path === page.path) ?? createVaultFile(page.path, true, false)
}

/** The id of the chat a page shows, and nothing for a page of another kind. */
export function getPageChatId(page: HomePage | null): string | null {
  return page?.kind === 'chat' ? page.id : null
}

/** The chat a page shows, and nothing for a page of another kind. */
export function findPageChat(chats: readonly Chat[], page: HomePage | null): Chat | undefined {
  return chats.find((one) => one.id === getPageChatId(page))
}

/** The page the foot is drawn for, `none` when nothing is open over the views. */
export function getFootPage(page: HomePage | null, isEditing: boolean) {
  return { kind: page?.kind ?? ('none' as const), isEditing }
}
