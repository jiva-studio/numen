import type { SearchScope } from '@/entities/file'
import type { getChatMatches } from '@/features/agent-chat'

export interface SearchGroups {
  readonly scope: SearchScope
  readonly chats: ReturnType<typeof getChatMatches>
  readonly scrollTop: number
}
