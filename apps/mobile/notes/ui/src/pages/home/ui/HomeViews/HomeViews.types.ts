import type { ChatArchive, ChatListRow } from '@/features/agent-chat'
import type { NotesViewProps } from '../NotesView/NotesView.types'

/** What the views of a vault are drawn from. */
export interface HomeViewsProps {
  readonly notes: NotesViewProps
  readonly chats: {
    readonly rows: readonly ChatListRow[]
    readonly archive?: ChatArchive
  }
  readonly isSimpleTransition?: boolean | undefined
}
