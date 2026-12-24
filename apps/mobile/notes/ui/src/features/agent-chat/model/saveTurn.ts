import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import type { Ask, ChatTurn, Reply } from '../lib/chat'
import { WORDS } from '../words'

type History = chathistory.ChatHistoryApi
type Question = Parameters<Ask>[0]
type Saved = Result<undefined, chathistory.HistoryError>

async function write<T>(send: () => Promise<Result<T, chathistory.HistoryError>>) {
  const result = await send()
  return !result.ok && result.error.code === 'unavailable' ? send() : result
}

export async function reserveTurn(history: History, question: Question, previous?: ChatTurn) {
  const interruption = previous?.interruption
  if (interruption) {
    const ended = await write(() =>
      history.turns.finishTurn({
        chatId: question.chatId,
        runId: interruption.runId,
        sequence: interruption.sequence + 1,
        text: '',
        status: 'interrupted',
      }),
    )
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
  const receipt = await write(() => history.turns.beginTurn(start))
  if (!receipt.ok) return asFailure(receipt.error.message)
  if (!receipt.value.isStarted) return asFailure(WORDS.chatAlreadyStarted)
  return asValue(createTurnWriter(history, start))
}

function readFinalOutput(answer: Result<Reply, string>, text: string) {
  if (!answer.ok)
    return { text: '', status: 'failed', error: answer.error || WORDS.notAnswered } as const
  if (!answer.value.text.startsWith(text))
    return { text: '', status: 'failed', error: WORDS.chatTextChanged } as const
  return { text: answer.value.text.slice(text.length), status: 'completed', error: '' } as const
}

function createTurnWriter(history: History, start: chathistory.TurnStart) {
  const { chatId, runId, questionId, answerId } = start
  let sequence = 0
  let text = ''
  let pending: Promise<Saved> = Promise.resolve(asValue(undefined))

  function append(next: string): void {
    if (next.length <= text.length || !next.startsWith(text)) return
    const part = next.slice(text.length)
    text = next
    const output = { chatId, runId, sequence: ++sequence, text: part }
    pending = pending.then((saved) =>
      saved.ok ? write(() => history.turns.appendOutput(output)) : saved,
    )
  }

  async function finish(answer: Result<Reply, string>): Promise<Saved> {
    const saved = await pending
    if (!saved.ok) return saved
    const final = readFinalOutput(answer, text)
    const output = { chatId, runId, sequence: sequence + 1, ...final }
    const result = await write(() => history.turns.finishTurn(output))
    if (result.ok && answer.ok && final.status === 'failed')
      return asFailure({ code: 'chat_text_changed', message: final.error })
    return result
  }

  return { runId, questionId, answerId, append, finish }
}
