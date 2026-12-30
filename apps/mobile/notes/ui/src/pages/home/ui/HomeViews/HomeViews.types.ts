import type { ChatArchive, ChatListRow } from '@/features/agent-chat'
import type { NotesViewProps } from '../NotesView/NotesView.types'

/** What the views of a vault are drawn from. The search of `notes` is drawn on the chats too, and its first download in place
 * of an empty Plex. */
export interface HomeViewsProps {
  readonly notes: NotesViewProps
  readonly chats: {
    readonly rows: readonly ChatListRow[]
    readonly archive: ChatArchive
  }
  readonly isPlexEmpty?: boolean
  readonly isSimpleTransition?: boolean | undefined
}
