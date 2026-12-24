import type { TextSearchHits, VaultFile } from '@/entities/file'
import type { ChatArchive, ChatListRow, ChatSearch } from '@/features/agent-chat'

/** What the views of a vault are drawn from. */
export interface HomeViewsProps {
  readonly files: readonly VaultFile[]
  readonly isListing?: boolean
  readonly recent: readonly string[]
  readonly fresh: string
  readonly query: string
  readonly textHits: TextSearchHits
  readonly isSearchPending?: boolean
  readonly downloading: string
  readonly newTitle: string
  readonly chats: readonly ChatListRow[]
  readonly archive?: ChatArchive
  readonly chatSearch?: ChatSearch
  readonly isSimpleTransition?: boolean | undefined
}
