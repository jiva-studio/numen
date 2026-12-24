import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import type { Ask, ChatTurn, Reply } from '../lib/chat'
import { WORDS } from '../words'

type History = chathistory.ChatHistoryApi
type Question = Parameters<Ask>[0]
type Saved = Result<undefined, chathistory.HistoryError>

/** A lost acknowledgement can be retried with the same identifiers and sequence. */
async function write<T>(send: () => Promise<Result<T, chathistory.HistoryError>>) {
  const result = await send()
  return !result.ok && result.error.code === 'unavailable' ? send() : result
}

export async function reserveTurn(history: History, question: Question, previous?: ChatTurn) {
  const interruption = previous?.interruption
  if (interruption) {
    const ended = await write(() =>
      history.finishTurn({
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
  const receipt = await write(() => history.beginTurn(start))
  if (!receipt.ok) return asFailure(receipt.error.message)
  if (!receipt.value.isStarted) return asFailure(WORDS.chatAlreadyStarted)
  return asValue(createTurnWriter(history, start))
}

/** The agent shows cumulative text. The archive accepts each new suffix once, in order. */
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
      saved.ok ? write(() => history.appendOutput(output)) : saved,
    )
  }

  async function finish(answer: Result<Reply, string>): Promise<Saved> {
    const saved = await pending
    if (!saved.ok) return saved
    const final = answer.ok ? answer.value.text : ''
    const output = {
      chatId,
      runId,
      sequence: sequence + 1,
      text: final.startsWith(text) ? final.slice(text.length) : '',
      status: answer.ok ? 'completed' : 'failed',
      error: answer.ok ? '' : answer.error || WORDS.notAnswered,
    } as const
    return write(() => history.finishTurn(output))
  }

  return { runId, questionId, answerId, append, finish }
}
