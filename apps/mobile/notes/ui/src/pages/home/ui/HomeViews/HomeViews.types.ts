import type { VaultFile } from '@/entities/file'
import type { Chat } from '@/features/agent-chat'

/** What the views of a vault are drawn from. */
export interface HomeViewsProps {
  readonly files: readonly VaultFile[]
  readonly recent: readonly string[]
  readonly fresh: string
  readonly query: string
  readonly textHits: ReadonlyMap<string, string>
  readonly downloading: string
  readonly newTitle: string
  readonly chats: readonly Chat[]
  readonly isSimpleTransition?: boolean | undefined
}
