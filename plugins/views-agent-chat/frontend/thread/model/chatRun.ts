import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
import type { acp, chathistory } from '@numen/plugin-sdk/contracts'

type History = Pick<chathistory.ChatHistoryApi, 'turns' | 'getMessages'> & {
  readonly context: chathistory.ChatContext
}
type Saved = Result<undefined, chathistory.HistoryError>

export interface ChatRun {
  readonly chatId: string
  readonly runId: string
  readonly questionId: string
  readonly answerId: string
  readonly parentId: string
  readonly earlier: readonly acp.EarlierMessage[]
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
  const earlier = await history.context.read(start.chatId, start.parentId)
  if (!earlier.ok) return earlier
  const first = await history.turns.beginTurn(start)
  const retry = !first.ok && first.error.code === 'unavailable'
  const receipt = retry ? await history.turns.beginTurn(start) : first
  if (!receipt.ok) return receipt
  if (!receipt.value.isStarted) {
    if (retry) {
      const closed = await closeUnacknowledgedTurn(history, start)
      if (!closed.ok) return closed
    }
    return asFailure({ code: 'already_started', message: 'error.alreadySaved' })
  }
  return asValue(createChatRun(history, start, earlier.value))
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

function createChatRun(
  history: History,
  start: chathistory.TurnStart,
  earlier: readonly acp.EarlierMessage[],
): ChatRun {
  const { chatId, runId, questionId, answerId } = start
  let text = ''

  function append(part: string) {
    text += part
  }

  async function save(status: chathistory.TurnOutcome, error: string): Promise<Saved> {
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

  async function finish(status: chathistory.TurnOutcome, error: string): Promise<Saved> {
    const saved = await save(status, error)
    if (saved.ok) {
      const answer = status === 'completed' ? text : ''
      history.context.append(earlier, { chatId, answerId, question: start.text, answer })
    }
    return saved
  }

  return { chatId, runId, questionId, answerId, parentId: start.parentId, earlier, append, finish }
}
