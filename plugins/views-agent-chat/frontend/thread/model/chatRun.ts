import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
import type { chathistory } from '@numen/plugin-sdk/contracts'

type History = Pick<chathistory.ChatHistoryApi, 'turns' | 'getMessages'>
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
  const first = await history.turns.beginTurn(start)
  const retry = !first.ok && first.error.code === 'unavailable'
  const receipt = retry ? await history.turns.beginTurn(start) : first
  if (!receipt.ok) return receipt
  if (!receipt.value.isStarted) {
    if (retry) {
      const closed = await closeUnacknowledgedTurn(history, start)
      if (!closed.ok) return closed
    }
    return asFailure({ code: 'already_started', message: 'This question is already saved.' })
  }
  return asValue(createChatRun(history, start))
}

async function closeUnacknowledgedTurn(history: History, start: chathistory.TurnStart) {
  const { chatId, runId, answerId } = start
  const page = await history.getMessages({ chatId, messageId: answerId })
  if (!page.ok) return page
  const answer = page.value.messages.find((message) => message.messageId === answerId)
  if (answer?.runId !== runId || answer.status !== 'pending') return asValue(undefined)
  return write(() =>
    history.turns.finishTurn({ chatId, runId, sequence: 1, status: 'interrupted', text: '' }),
  )
}

function createChatRun(history: History, start: chathistory.TurnStart): ChatRun {
  const { chatId, runId, questionId, answerId } = start
  let text = ''

  function append(part: string) {
    text += part
  }

  async function finish(status: chathistory.TurnOutcome, error: string): Promise<Saved> {
    const output = { chatId, runId, sequence: 1, text, status, error }
    const saved = await write(() => history.turns.finishTurn(output))
    if (saved.ok) return saved
    const page = await history.getMessages({ chatId, messageId: answerId })
    if (!page.ok) return saved
    const answer = page.value.messages.find((message) => message.messageId === answerId)
    return answer?.runId === runId &&
      answer.status === status &&
      answer.text === text &&
      answer.error === error
      ? asValue(undefined)
      : saved
  }

  return { chatId, runId, questionId, answerId, append, finish }
}
