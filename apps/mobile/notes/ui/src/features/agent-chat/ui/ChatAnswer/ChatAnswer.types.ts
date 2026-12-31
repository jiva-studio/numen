import type { ChatTurn, ReplyAction } from '../../lib/chat'

/**
 * The answer of the agent shown above the bar: the step it runs now, its text, whether it still works, what the person
 * can do with it, `note`, the line that says how its undo went, and the paths of the notes by the names links give them.
 */
export interface ShownChatAnswer {
  readonly chatId: string
  readonly previous: readonly ChatTurn[]
  readonly step: string
  readonly text: string
  readonly isRunning: boolean
  readonly actions: readonly ReplyAction[]
  readonly note?: string | undefined
  readonly notePaths: ReadonlyMap<string, string>
}
