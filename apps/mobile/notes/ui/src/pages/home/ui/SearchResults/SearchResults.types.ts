import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { SearchGroups } from './SearchGroups.types'

export interface SearchResultsProps {
  readonly files: readonly VaultFile[]
  readonly query: string
  readonly textHits: TextSearchHits
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly newTitle: string
  readonly groups?: SearchGroups
}
