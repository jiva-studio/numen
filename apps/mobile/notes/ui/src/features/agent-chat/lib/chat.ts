import type { Result } from '@numen/result'

/** Notes an agent's answer groups under a name. */
interface TurnGroup {
  readonly name: string
  readonly paths: readonly string[]
}

/**
 * What the agent answers: plain text, a thing it did and the note it did it in, or notes in groups. `run` names the
 * run of the question when it completed a change, which the core can undo.
 */
export interface Reply {
  readonly text: string
  readonly action?: string
  readonly path?: string
  readonly groups?: readonly TurnGroup[]
  readonly run?: string
}

/** What an undo of a run did: the notes given back their state before it, and those kept because they changed since. */
export interface Undone {
  readonly undone: readonly string[]
  readonly kept: readonly string[]
}

/** Undoes a run of the agent in the vault, or resolves to the line that says why it cannot. */
export type Undo = (vaultId: string, run: string) => Promise<Result<Undone, string>>

const getNoteName = (path: string): string => (path.split('/').at(-1) ?? path).replace(/\.md$/, '')

/** Formats what an undo did: the names of the notes it undid, then the names of those it kept. */
export function getUndoneText(result: Undone, words: { undone: string; kept: string }): string {
  const list = (paths: readonly string[]) => paths.map(getNoteName).join(', ')
  const lines = [
    result.undone.length > 0 || result.kept.length === 0
      ? [words.undone, list(result.undone)].filter(Boolean).join(': ')
      : '',
    result.kept.length > 0 ? `${words.kept}: ${list(result.kept)}` : '',
  ]
  return lines.filter(Boolean).join('. ')
}

/** One turn of a chat: the person's message, or the agent's reply. */
export interface ChatTurn extends Reply {
  readonly isMine: boolean
}

/** A conversation with the agent. */
export interface Chat {
  readonly id: string
  readonly title: string
  readonly when: string
  readonly turns: readonly ChatTurn[]
}

/** The reply the agent is giving now: the step it runs, the text so far, and whether it still works. */
export interface LiveTurn {
  readonly step: string
  readonly text: string
  readonly isRunning: boolean
}

/** A model the agent can answer with: the connection of the agent, the value of the model and its name. */
export interface AgentModel {
  readonly connectionId: string
  readonly value: string
  readonly title: string
}

/** The visible screen state captured when a message is sent. */
export interface AgentScreenContext {
  readonly kind: 'plex'
  readonly notePath: string
}

/** A message put to the agent: its text, the chat and the vault it belongs to, and the model chosen, if any. */
interface Question {
  readonly text: string
  readonly chatId: string
  readonly vaultId: string
  readonly model: AgentModel | null
  readonly screen?: AgentScreenContext
}

/**
 * Asks the agent and resolves to its reply, or to the line that says why it gave none. `show` receives the
 * reply as it grows.
 */
export type Ask = (
  question: Question,
  show: (live: LiveTurn) => void,
) => Promise<Result<Reply, string>>

/** The text a chat is shown by: the last thing the agent did, or the last thing said. */
export function getChatPreview(chat: Chat): string {
  const last = chat.turns.at(-1)
  return last?.action || last?.text || ''
}

/** The title of a chat opened by a message: the message, cut to fit one row. */
export function getChatTitle(text: string): string {
  return text.length > 34 ? `${text.slice(0, 32)}…` : text
}

/** Lists the models of the agent, the one it uses by default first, or says why it cannot. */
export type ListModels = () => Promise<Result<readonly AgentModel[], string>>

/** The agent a message is put to, the models it answers with, and the undo of a run that changed notes. */
export interface Agent {
  readonly ask: Ask
  readonly listModels: ListModels
  readonly undo: Undo
}
