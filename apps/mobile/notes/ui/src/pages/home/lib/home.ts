import { createVaultFile, type VaultFile } from '@/entities/file'
import type { NoteRole } from '@/entities/note'

/** What is open over the views: a note, a chat, or the settings of Numen Sync. */
export type HomePage =
  | { readonly kind: 'note'; readonly path: string }
  | { readonly kind: 'chat'; readonly id: string }
  | { readonly kind: 'sync' }

/** The words of the quiet line under a file that is not on the phone, or is coming to it. */
export interface MarkWords {
  readonly absent: string
  readonly downloading: string
}

/** The files of a vault whose title holds the query, by title. */
export function findItems(items: readonly VaultFile[], query: string): readonly VaultFile[] {
  const words = query.trim().toLowerCase()
  return items
    .filter((item) => item.title.toLowerCase().includes(words))
    .sort((first, second) => first.title.localeCompare(second.title))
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

/** The title a search offers to make a note with: the query, unless a file already has that title. */
export function getNewTitle(items: readonly VaultFile[], query: string): string {
  const title = query.trim()
  const taken = items.some((item) => item.title.toLowerCase() === title.toLowerCase())
  return taken ? '' : title
}

/** The note a new one is made from, and what the new one is to it. */
export interface NoteLink {
  readonly from: string
  readonly role: NoteRole
}
