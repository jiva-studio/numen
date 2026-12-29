import type { SearchExcerpt, VaultFile } from '@/entities/file'

/** The file of a row and its words: `meta` is the line under the title, `detail` and `when` are at the end of the row. */
export interface FileRowProps {
  readonly file: VaultFile
  readonly meta?: string
  readonly detail?: string
  readonly when?: string
  readonly isFresh?: boolean
  readonly isSearchResult?: boolean
  readonly excerpt?: SearchExcerpt | undefined
}
