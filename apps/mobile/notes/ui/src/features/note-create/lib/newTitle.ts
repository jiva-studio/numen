import type { VaultFile } from '@/entities/file'

/** The title a search offers to make a note with: the query, unless a note of the vault already has that title. */
export function getNewTitle(files: readonly VaultFile[], query: string): string {
  const title = query.trim()
  const wanted = title.toLowerCase()
  const isTaken = files.some((file) => file.isNote && file.title.toLowerCase() === wanted)
  return isTaken ? '' : title
}
