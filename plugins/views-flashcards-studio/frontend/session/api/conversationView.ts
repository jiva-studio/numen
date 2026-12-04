/**
 * The conversation view the agent chat plugin draws for this plugin to mount, as the two plugins agree on it.
 */
import type { ConnectionHost } from '@numen/plugin-sdk'

/** The capability under which the agent chat plugin draws a conversation. */
export const CONVERSATION_VIEW = 'md.numen.views.agent.chat.conversation'

/** What this plugin passes the conversation view it mounts. */
export interface ConversationContext {
  readonly connections: ConnectionHost
  readonly toolContext?: Readonly<Record<string, string>>
  readonly vault?: string
  readonly placeholder?: string
}
