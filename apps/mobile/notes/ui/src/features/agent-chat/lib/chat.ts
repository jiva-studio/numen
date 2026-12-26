import { asValue, type Result } from '@numen/result'
import type { acp } from '@numen/plugin-sdk/contracts'
import { WORDS } from '../words'
import type { ChatSearch } from './chatList'

/** A note a reply changed, by the path it has now, or deleted, by the path it had. */
export interface TurnChange {
  readonly path: string
  readonly isDeleted?: boolean
}

/** Notes an agent's answer groups under a name. */
interface TurnGroup {
  readonly name: string
  readonly paths: readonly string[]
}

/**
 * What the agent answers: plain text, the notes it changed, or notes in groups. `run` names the run of the question
 * when it changed notes, which the core can undo; it comes without `changes` when they could not be read.
 */
export interface Reply {
  readonly text: string
  readonly isStopped?: true
  readonly failure?: string
  readonly changes?: readonly TurnChange[]
  readonly groups?: readonly TurnGroup[]
  readonly run?: string
}

export function getTaskReply(
  answered: Result<string, string>,
  state: { readonly isStopped: boolean; readonly text: string },
  change: Pick<Reply, 'changes' | 'run'> | undefined,
  runId: string | undefined,
): Result<Reply, string> {
  if (state.isStopped) return asValue({ text: state.text, isStopped: true, ...change })
  if (answered.ok) return asValue({ text: answered.value, ...change })
  if (!change) return answered
  if (!runId) return asValue({ text: answered.error, ...change })
  const text = [state.text, answered.error].filter(Boolean).join('\n')
  return asValue({ text, failure: answered.error, ...change })
}

/** What an undo of a run did: the notes given back their state before it, and those kept because they changed since. */
export interface Undone {
  readonly undone: readonly string[]
  readonly kept: readonly string[]
}

/** Undoes a run of the agent in the vault, or resolves to the line that says why it cannot. */
export type Undo = (vaultId: string, run: string) => Promise<Result<Undone, string>>

/** Formats the name of a note from its path. */
export const getNoteName = (path: string): string =>
  (path.split('/').at(-1) ?? path).replace(/\.md$/, '')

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
export interface ReplyUndo {
  readonly isOffered: boolean
  readonly note?: string
}

/** Reads what each of the runs changed in the vault since a time, in milliseconds since the Unix epoch. */
export type ReadRunReplies = (
  vaultId: string,
  runs: readonly string[],
  since: number,
) => Promise<ReadonlyMap<string, Pick<Reply, 'changes' | 'run'>>>

/** One turn of a chat: the person's message, or the agent's reply. A reply has `undo` once its undo was asked for. */
export interface ChatTurn extends Reply {
  readonly isMine: boolean
  readonly hasSaveError?: true
  readonly messageId?: string
  readonly interruption?: { readonly runId: string }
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

/**
 * A message put to the agent: its text, what was said in the chat before it, the chat and the vault it belongs to, and
 * the model it is put to.
 */
interface Question {
  readonly text: string
  readonly earlier?: readonly acp.EarlierMessage[]
  readonly chatId: string
  readonly runId?: string
  readonly vaultId: string
  readonly model: AgentModel
  readonly screen?: AgentScreenContext
}

/**
 * Asks the agent and resolves to its reply, or to the line that says why it gave none. `show` receives the
 * reply as it grows, and aborting `signal` cancels the task.
 */
export type Ask = (
  question: Question,
  show: (live: LiveTurn) => void,
  signal?: AbortSignal,
) => Promise<Result<Reply, string>>

const splitChanges = (changes: readonly TurnChange[] = []) => ({
  deleted: changes.filter((change) => change.isDeleted),
  kept: changes.filter((change) => !change.isDeleted),
})

/** Formats a reply as one line: its text, or without one the names of the notes it deleted and changed. */
export function getReplyLine({ text, changes, run }: Reply): string {
  if (text) return text
  const { deleted, kept } = splitChanges(changes)
  const formatNames = (word: string, notes: readonly TurnChange[]): string =>
    notes.length > 0 ? `${word}: ${notes.map(({ path }) => getNoteName(path)).join(', ')}` : ''
  const names = [formatNames(WORDS.deleted, deleted), formatNames(WORDS.changed, kept)]
  return names.filter(Boolean).join('. ') || (run ? WORDS.changed : '')
}

function getChatTitle(text: string): string {
  return text.length > 34 ? `${text.slice(0, 32)}…` : text
}

function putTurn(turns: readonly ChatTurn[], next: ChatTurn) {
  const index = next.messageId ? turns.findIndex((turn) => turn.messageId === next.messageId) : -1
  if (index < 0) return [...turns, next]
  const updated = turns.slice()
  updated[index] = next
  return updated
}

export function updateChat(
  chats: readonly Chat[],
  now: string,
  update: { chatId: string; text: string; turn: ChatTurn },
): readonly Chat[] {
  const { chatId, text, turn } = update
  const exists = chats.some((chat) => chat.id === chatId)
  return exists
    ? chats.map((chat) =>
        chat.id === chatId
          ? {
              ...chat,
              title: chat.turns.length ? chat.title : getChatTitle(text),
              when: now,
              turns: putTurn(chat.turns, turn),
            }
          : chat,
      )
    : [{ id: chatId, title: getChatTitle(text), when: now, turns: [turn] }, ...chats]
}

/** Lists the models of the agent, the one it uses by default first, or says why it cannot. */
export type ListModels = () => Promise<Result<readonly AgentModel[], string>>

/** The agent a message is put to, the models it answers with, and the undo of a run that changed notes. */
export interface Agent {
  readonly searchHistory?: ChatSearch
  readonly ask: Ask
  readonly listModels: ListModels
  readonly undo: Undo
  readonly readRunReplies: ReadRunReplies
}

/** Lists what the reply changed, the deleted notes first; nothing once the changes were undone. */
export function getReplyChanges(turn: ChatTurn): readonly TurnChange[] {
  if (turn.undo && !turn.undo.isOffered) return []
  const { deleted, kept } = splitChanges(turn.changes)
  return [...deleted, ...kept]
}
