import type { Result } from '@numen/result'

/** One change of a reply: the line of the tool, and the note it changed, if it names one. */
export interface TurnChange {
  readonly action: string
  readonly path?: string
  readonly isDeleted?: boolean
}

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
  readonly changes?: readonly TurnChange[]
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

/** How the undo of a reply went: `note` says it once it ended, and `isOffered` whether it can be asked for again. */
interface ReplyUndo {
  readonly isOffered: boolean
  readonly note?: string
}

/** One turn of a chat: the person's message, or the agent's reply. A reply has `undo` once its undo was asked for. */
export interface ChatTurn extends Reply {
  readonly isMine: boolean
  readonly undo?: ReplyUndo
}

/** What the person can do with a reply. */
export type ReplyAction = 'undo'

/** Lists what the person can do with the reply now: a run that changed notes can be undone once. */
export function getReplyActions(turn: ChatTurn): readonly ReplyAction[] {
  return turn.run && (turn.undo?.isOffered ?? true) ? ['undo'] : []
}

/** A conversation with the agent. */
export interface Chat {
  readonly id: string
  readonly title: string
  readonly when: string
  readonly turns: readonly ChatTurn[]
}

/** Finds the reply the run of the agent gave. */
export function findRunReply(chats: readonly Chat[], run: string): ChatTurn | undefined {
  return chats.flatMap((chat) => chat.turns).find((turn) => turn.run === run)
}

/** Returns the chats with how the undo of the run went. */
export function setRunUndo(chats: readonly Chat[], run: string, undo: ReplyUndo): readonly Chat[] {
  const isOfRun = (turn: ChatTurn): boolean => turn.run === run
  return chats.map((chat) =>
    chat.turns.some(isOfRun)
      ? { ...chat, turns: chat.turns.map((turn) => (isOfRun(turn) ? { ...turn, undo } : turn)) }
      : chat,
  )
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

/**
 * What the person has on the screen when a message is sent: Plex with a note in its center, an open note or an open
 * recording. In a chat opened from an answer it is what was open before the chat, marked with `isPrevious`.
 */
export type AgentScreenContext = (
  | { readonly kind: 'plex' | 'note'; readonly notePath: string }
  | { readonly kind: 'recording'; readonly filePath: string }
) & { readonly isPrevious?: true }

/** A message put to the agent: its text, the chat and the vault it belongs to, and the model it is put to. */
interface Question {
  readonly text: string
  readonly chatId: string
  readonly vaultId: string
  readonly model: AgentModel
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

/** Lists what the reply changed, the deleted notes first; nothing once the changes were undone. */
export function getReplyChanges(turn: ChatTurn): readonly TurnChange[] {
  if (turn.undo && !turn.undo.isOffered) return []
  if (turn.changes) {
    const isDeleted = (change: TurnChange): boolean => change.isDeleted === true
    return [
      ...turn.changes.filter(isDeleted),
      ...turn.changes.filter((change) => !isDeleted(change)),
    ]
  }
  return turn.action ? [{ action: turn.action, ...(turn.path ? { path: turn.path } : {}) }] : []
}
