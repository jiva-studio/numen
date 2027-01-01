import { describe, expect, it, vi } from 'vitest'
import { acp, chathistory } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asFailure, asValue } from '@numen/result'
import { t } from '@/shared/lib/t'
import { reserveTurn } from './saveTurn'

const question = {
  chatId: 'march',
  vaultId: 'garden',
  text: 'What is planted?',
  model: { connectionId: 'agent', value: 'heron', title: 'Heron' },
}
const offline = asFailure({ code: 'unavailable', message: 'Lost acknowledgement' })
const denied = {
  ok: false,
  error: { code: 'failed_precondition', message: 'The chat changed' },
} as const
const duplicate = asFailure(t('chat.chatAlreadyStarted'))
const reply = asValue({ text: 'Peas' })

function createHistory() {
  const archive = chathistorytest.createMemoryArchive()
  const getMessages = vi.fn(archive.getMessages)
  const context = chathistory.createChatContext({ getMessages })
  const beginTurn = vi.fn(archive.turns.beginTurn)
  const finishTurn = vi.fn(archive.turns.finishTurn)
  return {
    archive,
    getMessages,
    turns: { beginTurn, finishTurn },
    context: { read: vi.fn(context.read), append: vi.fn(context.append) },
  }
}

type History = ReturnType<typeof createHistory>

async function openWriter(history: History) {
  const reservation = await reserveTurn(history, question)
  if (!reservation.ok) throw new Error(reservation.error)
  return reservation.value
}

function loseReservation(history: History) {
  history.turns.beginTurn
    .mockImplementationOnce(async (start) => {
      await history.archive.turns.beginTurn(start)
      return offline
    })
    .mockImplementationOnce(async ({ chatId, runId, answerId }) =>
      asValue({ chatId, runId, answerId, revision: 1, isStarted: false }),
    )
}

function changeAnswer(history: History, change: Partial<chathistory.SavedMessage> | undefined) {
  history.getMessages.mockImplementationOnce(async (query) => {
    const page = await history.archive.getMessages(query)
    if (!page.ok) return page
    const [prompt, answer] = page.value.messages
    const messages = change ? [prompt!, { ...answer!, ...change }] : [prompt!]
    return asValue({ ...page.value, messages })
  })
}

describe('reserving the next turn', () => {
  it('stops before dispatch when the prior interruption cannot be settled', async () => {
    const history = createHistory()
    history.turns.finishTurn.mockResolvedValueOnce(denied)
    const result = await reserveTurn(history, question, {
      isMine: false,
      text: '',
      messageId: 'answer',
      interruption: { runId: 'previous' },
    })
    expect(result).toStrictEqual(asFailure(denied.error.message))
    expect(history.turns.finishTurn).toHaveBeenCalledExactlyOnceWith({
      chatId: 'march',
      runId: 'previous',
      sequence: 1,
      text: '',
      status: 'interrupted',
    })
    expect(history.context.read).not.toHaveBeenCalled()
    expect(history.turns.beginTurn).not.toHaveBeenCalled()
  })

  it('stops before dispatch on a failed read of the earlier messages', async () => {
    const history = createHistory()
    history.context.read.mockResolvedValueOnce(denied)
    const result = await reserveTurn(history, question, {
      isMine: false,
      text: 'Earlier',
      messageId: 'answer',
    })
    expect(result).toStrictEqual(asFailure(denied.error.message))
    expect(history.context.read).toHaveBeenCalledExactlyOnceWith('march', 'answer')
    expect(history.turns.beginTurn).not.toHaveBeenCalled()
  })

  it('retries a reservation only after an unavailable response', async () => {
    const history = createHistory()
    history.turns.beginTurn.mockResolvedValueOnce(denied)
    expect(await reserveTurn(history, question)).toStrictEqual(asFailure(denied.error.message))
    expect(history.turns.beginTurn).toHaveBeenCalledTimes(1)
  })

  it('reports a failed lookup after the retry returns an existing reservation', async () => {
    const history = createHistory()
    loseReservation(history)
    history.getMessages.mockResolvedValueOnce(denied)
    expect(await reserveTurn(history, question)).toStrictEqual(asFailure(denied.error.message))
    expect(history.turns.finishTurn).not.toHaveBeenCalled()
  })

  it('interrupts a matching pending reservation once and reports the interruption error', async () => {
    const history = createHistory()
    loseReservation(history)
    history.turns.finishTurn.mockResolvedValueOnce(denied)
    expect(await reserveTurn(history, question)).toStrictEqual(asFailure(denied.error.message))
    const start = history.turns.beginTurn.mock.calls[0]![0]
    expect(history.turns.beginTurn.mock.calls[1]![0]).toStrictEqual(start)
    expect(history.getMessages).toHaveBeenCalledExactlyOnceWith({
      chatId: 'march',
      messageId: start.answerId,
    })
    expect(history.turns.finishTurn).toHaveBeenCalledExactlyOnceWith({
      chatId: 'march',
      runId: start.runId,
      sequence: 1,
      text: '',
      status: 'interrupted',
    })
  })

  it.each([
    ['a missing answer', undefined],
    ['a different run', { runId: 'other' }],
    ['a completed answer', { status: 'completed' }],
  ] as const)('preserves %s after a duplicate receipt', async (_, change) => {
    const history = createHistory()
    loseReservation(history)
    changeAnswer(history, change)
    expect(await reserveTurn(history, question)).toStrictEqual(duplicate)
    expect(history.turns.finishTurn).not.toHaveBeenCalled()
  })
})

describe('saving a reply', () => {
  it('keeps the latest streamed text and appends the completed answer once', async () => {
    const history = createHistory()
    const writer = await openWriter(history)
    expect(writer.getText()).toBe('')
    writer.remember('P')
    writer.remember('Pe')
    expect(writer.getText()).toBe('Pe')
    expect(await writer.finish(reply)).toStrictEqual(asValue(undefined))
    expect(history.turns.finishTurn).toHaveBeenCalledExactlyOnceWith({
      chatId: 'march',
      runId: writer.runId,
      sequence: 1,
      text: 'Peas',
      status: 'completed',
      error: '',
    })
    expect(history.getMessages).not.toHaveBeenCalled()
    expect(await history.context.read('march', writer.answerId)).toStrictEqual(
      asValue(acp.createEarlierTurn(question.text, 'Peas')),
    )
    expect(history.getMessages).not.toHaveBeenCalled()
  })

  it('checks the stored answer after both acknowledgements are lost', async () => {
    const history = createHistory()
    const writer = await openWriter(history)
    history.turns.finishTurn
      .mockImplementationOnce(async (end) => {
        await history.archive.turns.finishTurn(end)
        return offline
      })
      .mockResolvedValueOnce(offline)
    expect(await writer.finish(reply)).toStrictEqual(asValue(undefined))
    expect(history.turns.finishTurn).toHaveBeenCalledTimes(2)
    expect(history.getMessages).toHaveBeenCalledExactlyOnceWith({
      chatId: 'march',
      messageId: writer.answerId,
    })
    expect(history.context.append).toHaveBeenCalledTimes(1)
  })

  it('preserves the save failure when the verification read fails', async () => {
    const history = createHistory()
    const writer = await openWriter(history)
    history.turns.finishTurn.mockResolvedValueOnce(denied)
    history.getMessages.mockResolvedValueOnce(offline)
    expect(await writer.finish(reply)).toStrictEqual(denied)
    expect(history.turns.finishTurn).toHaveBeenCalledTimes(1)
    expect(history.context.append).not.toHaveBeenCalled()
  })

  it.each([
    ['a missing answer', undefined],
    ['a different run', { runId: 'other' }],
    ['a stopped answer', { status: 'stopped' }],
    ['different text', { text: 'Beans' }],
    ['a recorded error', { error: 'Timeout' }],
  ] as const)('rejects %s when checking the saved reply', async (_, change) => {
    const history = createHistory()
    const writer = await openWriter(history)
    history.turns.finishTurn.mockImplementationOnce(async (end) => {
      await history.archive.turns.finishTurn(end)
      return denied
    })
    changeAnswer(history, change)
    expect(await writer.finish(reply)).toStrictEqual(denied)
    expect(history.context.append).not.toHaveBeenCalled()
  })
})
