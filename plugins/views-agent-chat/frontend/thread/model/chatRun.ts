import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'

type History = Pick<chathistory.ChatHistoryApi, 'beginTurn' | 'appendOutput' | 'finishTurn'>
type Saved = Result<undefined, chathistory.HistoryError>

export interface ChatRun {
  readonly chatId: string
  readonly runId: string
  readonly questionId: string
  readonly answerId: string
  append(text: string): void
  finish(status: chathistory.TurnOutcome, error: string): Promise<Saved>
}

async function write<T>(send: () => Promise<Result<T, chathistory.HistoryError>>) {
  const result = await send()
  return !result.ok && result.error.code === 'unavailable' ? send() : result
}

/** A question can reach the provider only after the archive reserves its answer. */
export async function reserveChatRun(
  history: History,
  start: chathistory.TurnStart,
): Promise<Result<ChatRun, chathistory.HistoryError>> {
  const receipt = await write(() => history.beginTurn(start))
  if (!receipt.ok) return receipt
  if (!receipt.value.isStarted) {
    return asFailure({ code: 'already_started', message: 'This question is already saved.' })
  }
  return asValue(createChatRun(history, start))
}

function createChatRun(history: History, start: chathistory.TurnStart): ChatRun {
  const { chatId, runId, questionId, answerId } = start
  let sequence = 0
  let pending: Promise<Saved> = Promise.resolve(asValue(undefined))

  function append(text: string) {
    if (!text) return
    const output = { chatId, runId, sequence: ++sequence, text }
    pending = pending.then((result) =>
      result.ok ? write(() => history.appendOutput(output)) : result,
    )
  }

  async function finish(status: chathistory.TurnOutcome, error: string): Promise<Saved> {
    const saved = await pending
    if (!saved.ok) return saved
    const output = { chatId, runId, sequence: sequence + 1, text: '', status, error }
    return write(() => history.finishTurn(output))
  }

  return { chatId, runId, questionId, answerId, append, finish }
}
