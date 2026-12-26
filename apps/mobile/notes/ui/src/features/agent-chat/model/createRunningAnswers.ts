import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Ask, LiveTurn } from '../lib/chat'
import type { reserveTurn } from './saveTurn'

type Writer = Extract<Awaited<ReturnType<typeof reserveTurn>>, { ok: true }>['value']

/** The answers the agent is giving now, each stopped once its chat is deleted. */
export function createRunningAnswers(
  ask: Ask,
  history: Pick<chathistory.ChatHistoryApi, 'getMessages'> | undefined,
) {
  const running = new Map<AbortController, string>()

  /** Asks the agent and saves its answer. Nothing is saved of a chat deleted meanwhile. */
  async function answer(
    question: Parameters<Ask>[0],
    writer: Writer | undefined,
    show: (turn: LiveTurn) => void,
  ) {
    const stop = new AbortController()
    running.set(stop, question.chatId)
    const showAndKeep = (turn: LiveTurn): void => {
      show(turn)
      if (turn.isRunning) writer?.remember(turn.text)
    }
    const answered = await ask(question, showAndKeep, stop.signal)
    const isDeleted = stop.signal.aborted
    const saved = isDeleted ? undefined : await writer?.finish(answered)
    running.delete(stop)
    return { answered, saved, isDeleted }
  }

  async function stopDeleted(): Promise<void> {
    if (!history) return
    for (const [stop, chatId] of running) {
      const page = await history.getMessages({ chatId, limit: 1 })
      if (!page.ok && page.error.code === 'not_found') stop.abort()
    }
  }

  return { answer, stopDeleted }
}
