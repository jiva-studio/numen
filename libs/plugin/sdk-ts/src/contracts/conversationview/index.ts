/**
 * The contract of the view that draws one conversation with an agent for another plugin to mount.
 */
import type { ConnectionHost } from '../../connections'

/** The capability under which the view is registered and mounted. */
export const CAPABILITY = 'md.numen.views.agent.chat.conversation'

/**
 * What a plugin passes the conversation view it mounts. The view runs its tasks on the connections of
 * the mounting plugin and calls the tools of a task with the keys of `toolContext`.
 */
export interface Context {
  readonly connections: ConnectionHost
  readonly toolContext?: Readonly<Record<string, string>>
  readonly vault?: string
  readonly placeholder?: string
}
