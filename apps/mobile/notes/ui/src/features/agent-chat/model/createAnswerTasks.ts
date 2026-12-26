import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Ask, LiveTurn } from '../lib/chat'
import type { reserveTurn } from './saveTurn'

type Writer = Extract<Awaited<ReturnType<typeof reserveTurn>>, { ok: true }>['value']

/** The answers the agent is giving now, each stopped once its chat is deleted. */
export function createAnswerTasks(
  ask: Ask,
  history: Pick<chathistory.ChatHistoryApi, 'getMessages'> | undefined,
) {
  const tasks = new Map<AbortController, string>()
  /** The run whose answer each chat waits for. The history takes no question before it ends. */
  const answering = new Map<string, number>()

  /** Takes the chat for the run, or says that it waits for the answer of another. */
  function claim(chatId: string, run: number): boolean {
    if (answering.has(chatId)) return false
    answering.set(chatId, run)
    return true
  }

  function release(chatId: string, run: number): void {
    if (answering.get(chatId) === run) answering.delete(chatId)
  }

  /** Asks the agent and saves its answer. Nothing is saved of a chat deleted meanwhile. */
  async function answer(
    question: Parameters<Ask>[0],
    writer: Writer | undefined,
    show: (turn: LiveTurn) => void,
  ) {
    const stop = new AbortController()
    tasks.set(stop, question.chatId)
    const showAndKeep = (turn: LiveTurn): void => {
      show(turn)
      if (turn.isRunning) writer?.remember(turn.text)
    }
    const answered = await ask(question, showAndKeep, stop.signal)
    const isDeleted = stop.signal.aborted
    const saved = isDeleted ? undefined : await writer?.finish(answered)
    tasks.delete(stop)
    return { answered, saved, isDeleted }
  }

  async function stopDeletedChats(): Promise<void> {
    if (!history) return
    for (const [stop, chatId] of tasks) {
      const page = await history.getMessages({ chatId, limit: 1 })
      if (!page.ok && page.error.code === 'not_found') stop.abort()
    }
  }

  return { answer, stopDeletedChats, claim, release }
}
