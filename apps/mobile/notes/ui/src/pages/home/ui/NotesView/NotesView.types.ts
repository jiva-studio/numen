import type { SlotView } from '@numen/plugin-host'
import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { FirstDownload } from '@/entities/synced-vault'
import type { SearchGroups } from '../SearchResults/SearchGroups.types'

/** What the list of the files of a vault is drawn from. */
export interface NotesViewProps {
  readonly files: readonly VaultFile[]
  readonly vaultName: string
  readonly firstDownload: FirstDownload
  readonly recent: readonly string[]
  readonly recentActions?: readonly SlotView[]
  readonly fresh: string
  readonly query: string
  readonly textHits: TextSearchHits
  readonly groups?: SearchGroups
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly newTitle: string
  readonly footHeight?: number
}
