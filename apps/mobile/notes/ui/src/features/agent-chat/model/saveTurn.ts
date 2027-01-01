import type { acp, chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import type { Ask, ChatTurn, Reply } from '../lib/chat'

type History = Pick<chathistory.ChatHistoryApi, 'turns' | 'getMessages'>
type ContextualHistory = History & { readonly context: chathistory.ChatContext }
type Question = Parameters<Ask>[0]
type Saved = Result<undefined, chathistory.HistoryError>

async function write<T>(send: () => Promise<Result<T, chathistory.HistoryError>>) {
  const result = await send()
  return !result.ok && result.error.code === 'unavailable' ? send() : result
}

async function closeUnacknowledgedTurn(history: History, start: chathistory.TurnStart) {
  const { chatId, runId, answerId } = start
  const page = await history.getMessages({ chatId, messageId: answerId })
  if (!page.ok) return asFailure(page.error.message)
  const answer = page.value.messages.find((message) => message.messageId === answerId)
  if (answer?.runId === runId && answer.status === 'pending') {
    const result = await finishInterrupted(history, chatId, runId)
    if (!result.ok) return asFailure(result.error.message)
  }
  return asFailure(t('chat.chatAlreadyStarted'))
}

async function finishInterrupted(history: History, chatId: string, runId: string) {
  return write(() => history.turns.finishTurn({
    chatId, runId, sequence: 1, text: '', status: 'interrupted',
  }))
}

export async function reserveTurn(
  history: ContextualHistory,
  question: Question,
  previous?: ChatTurn,
) {
  const interruption = previous?.interruption
  if (interruption) {
    const ended = await finishInterrupted(history, question.chatId, interruption.runId)
    if (!ended.ok) return asFailure(ended.error.message)
  }
  const start = {
    chatId: question.chatId,
    runId: crypto.randomUUID(),
    questionId: crypto.randomUUID(),
    answerId: crypto.randomUUID(),
    parentId: previous?.messageId ?? '',
    text: question.text,
    agent: question.model.connectionId,
    model: question.model.value,
  }
  const earlier = await history.context.read(start.chatId, start.parentId)
  if (!earlier.ok) return asFailure(earlier.error.message)
  return beginTurn(history, start, earlier.value)
}

async function beginTurn(
  history: ContextualHistory,
  start: chathistory.TurnStart,
  earlier: readonly acp.EarlierMessage[],
) {
  const first = await history.turns.beginTurn(start)
  const retry = !first.ok && first.error.code === 'unavailable'
  const receipt = retry ? await history.turns.beginTurn(start) : first
  if (!receipt.ok) return asFailure(receipt.error.message)
  if (!receipt.value.isStarted) {
    return retry ? closeUnacknowledgedTurn(history, start) : asFailure(t('chat.chatAlreadyStarted'))
  }
  return asValue(createTurnWriter(history, start, earlier))
}

function readFinalOutput(answer: Result<Reply, string>, text: string) {
  if (!answer.ok)
    return { text, status: 'failed', error: answer.error || t('chat.notAnswered') } as const
  const { failure, isStopped } = answer.value
  if (failure) return { text, status: 'failed', error: failure } as const
  return { text: answer.value.text, status: isStopped ? 'stopped' : 'completed', error: '' } as const
}

function createTurnWriter(
  history: ContextualHistory,
  start: chathistory.TurnStart,
  earlier: readonly acp.EarlierMessage[],
) {
  const { chatId, runId, questionId, answerId } = start
  let text = ''

  function remember(next: string): void {
    text = next
  }

  async function save(output: chathistory.TurnEnd): Promise<Saved> {
    const saved = await write(() => history.turns.finishTurn(output))
    if (saved.ok) return saved
    const page = await history.getMessages({ chatId, messageId: answerId })
    if (!page.ok) return saved
    const message = page.value.messages.find((entry) => entry.messageId === answerId)
    return message?.runId === runId && message.status === output.status &&
      message.text === output.text && message.error === output.error
      ? asValue(undefined)
      : saved
  }

  async function finish(answer: Result<Reply, string>): Promise<Saved> {
    const output = readFinalOutput(answer, text)
    const saved = await save({ chatId, runId, sequence: 1, ...output })
    if (saved.ok) {
      const finished = output.status === 'completed' ? output.text : ''
      history.context.append(earlier, { chatId, answerId, question: start.text, answer: finished })
    }
    return saved
  }

  const savedTurn = { parentId: start.parentId, answerId }
  return { runId, questionId, answerId, savedTurn, earlier, remember, finish, getText: () => text }
}
