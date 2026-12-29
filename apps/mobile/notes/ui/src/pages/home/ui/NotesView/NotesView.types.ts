import type { SlotView } from '@numen/plugin-sdk'
import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { SearchGroups } from '../SearchResults/SearchGroups.types'

/** What the list of the files of a vault is drawn from. */
export interface NotesViewProps {
  readonly files: readonly VaultFile[]
  readonly isListing?: boolean
  readonly recent: readonly string[]
  /** The views plugins place beside the heading of the recent notes. */
  readonly recentActions?: readonly SlotView[]
  readonly fresh: string
  readonly query: string
  readonly textHits: TextSearchHits
  readonly groups?: SearchGroups
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly newTitle: string
}
