import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { ChatArchive, ChatListRow } from '@/features/agent-chat'
import type { SearchGroups } from '../SearchResults/SearchGroups.types'

/** What the views of a vault are drawn from. */
export interface HomeViewsProps {
  readonly files: readonly VaultFile[]
  readonly isListing?: boolean
  readonly recent: readonly string[]
  readonly fresh: string
  readonly query: string
  readonly textHits: TextSearchHits
  readonly groups?: SearchGroups
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly newTitle: string
  readonly chats: {
    readonly rows: readonly ChatListRow[]
    readonly archive?: ChatArchive
  }
  readonly isSimpleTransition?: boolean | undefined
}
