import type { TextSearchHits, VaultFile } from '@/entities/file'

/** What the list of the files of a vault is drawn from. */
export interface NotesViewProps {
  readonly files: readonly VaultFile[]
  readonly isListing?: boolean
  readonly recent: readonly string[]
  readonly fresh: string
  readonly query: string
  readonly textHits: TextSearchHits
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly newTitle: string
}
