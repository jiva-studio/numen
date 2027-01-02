import type { VaultFile } from '@/entities/file'
import type { Chat, LiveTurn } from '../../lib/chat'
import type { ReplyMarks } from '../../lib/replyIcons'
import type { ChatTarget } from '../../lib/replyLinks'

export interface ChatPageProps {
  readonly chat: Chat
  readonly files: readonly VaultFile[]
  readonly notePaths?: ReadonlyMap<string, string>
  /** What the icons under the replies show, by message. */
  readonly marks?: ReadonlyMap<string, ReplyMarks>
  readonly live?: LiveTurn | null
  readonly footHeight?: number
  readonly target?: ChatTarget
  readonly hasEarlier?: boolean
  readonly hasLater?: boolean
}
