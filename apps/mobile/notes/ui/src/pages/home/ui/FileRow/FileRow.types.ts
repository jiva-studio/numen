import type { SearchExcerpt, VaultFile } from '@/entities/file'

/** A file of a list: `meta` stands under its title, `detail` and `when` at the end of the row. */
export interface FileRowProps {
  readonly file: VaultFile
  readonly meta?: string
  readonly detail?: string
  readonly when?: string
  readonly isFresh?: boolean
  readonly isSearchResult?: boolean
  readonly excerpt?: SearchExcerpt | undefined
}
