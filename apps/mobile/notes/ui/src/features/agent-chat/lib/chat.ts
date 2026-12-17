/** Notes an agent's answer groups under a name. */
export interface TurnGroup {
  readonly name: string
  readonly paths: readonly string[]
}

/** What the agent answers: plain text, a thing it did, or notes in groups. */
export interface Reply {
  readonly text: string
  readonly action?: string
  readonly path?: string
  readonly groups?: readonly TurnGroup[]
}

/** One turn of a chat: the person's message, or the agent's reply. */
export interface ChatTurn extends Reply {
  readonly isMine: boolean
  readonly isUndone?: boolean
}

/** A conversation with the agent. */
export interface Chat {
  readonly id: string
  readonly title: string
  readonly when: string
  readonly turns: readonly ChatTurn[]
}

/** Asks the agent and resolves to its reply, or to nothing when no agent answers. */
export type Ask = (text: string) => Promise<Reply | null>

/** The text a chat is shown by: the last thing the agent did, or the last thing said. */
export function getChatPreview(chat: Chat): string {
  const last = chat.turns.at(-1)
  return last?.action || last?.text || ''
}

/** The title of a chat opened by a message: the message, cut to fit one row. */
export function getChatTitle(text: string): string {
  return text.length > 34 ? `${text.slice(0, 32)}…` : text
}
