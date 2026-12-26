import type { Ref } from 'vue'
import type { Clock } from '@numen/ui'
import { asFailure, asValue, type Result } from '@numen/result'
import { chathistory } from '@numen/plugin-sdk/contracts'
import {
  updateChat,
  type AgentModel,
  type AgentScreenContext,
  type Ask,
  type Chat,
  type ChatTurn,
  type LiveTurn,
  type Reply,
  type Undo,
} from '../lib/chat'
import { listEarlierMessages } from '../lib/earlier'
import { getDisplayedReply, getReplyTurn, withSaveError } from './replyTurn'
import type { ChatSearch } from '../lib/chatList'
import { reserveTurn } from './saveTurn'
import { createRunningAnswers } from './createRunningAnswers'
import type { useChatArchive } from './useChatArchive'

/** What the chats are drawn from and talk to: the vault each message is put in, and the model it is put to. */
export interface ChatsOptions {
  readonly initial: readonly Chat[]
  readonly ask: Ask
  readonly now: string
  readonly vaultId: string
  readonly getModel: () => Promise<Result<AgentModel, string>>
  readonly clock: Pick<Clock, 'now'>
  readonly undo: Undo
  readonly history?: chathistory.ChatHistoryApi
  readonly searchHistory?: ChatSearch | undefined
}

export interface SendSnapshot {
  readonly startedAt?: number
  readonly screen?: AgentScreenContext | undefined
}

interface AnswerDisplay {
  start(chatId: string, run: number, isCard: boolean): void
  showTurn(chatId: string, run: number, turn: LiveTurn): void
  settle(chatId: string, run: number, reply: Reply): void
  drop(run: number): void
}

type Archive = ReturnType<typeof useChatArchive>
type MessageWindow = Archive['opened']['value']

function canShowQuestion(archive: Archive | undefined, inChat: string | null, selected: MessageWindow | undefined) {
  if (!archive) return false
  const current = archive.opened.value
  return inChat === null ? current === selected : current?.chatId === inChat && !current.hasLater
}

async function readPrevious(
  archive: Archive | undefined,
  chats: Ref<readonly Chat[]>,
  chatId: string,
) {
  const page = archive?.opened.value
  const previous = chats.value.find((chat) => chat.id === chatId)?.turns.at(-1)
  if (archive && page?.chatId === chatId && (page.hasLater || previous?.hasSaveError)) {
    const latest = await archive.open({ chatId })
    if (!latest.ok) return asFailure(latest.error)
    return asValue(latest.value.turns.at(-1))
  }
  return asValue(previous)
}

const createContextualHistory = (history: chathistory.ChatHistoryApi) => ({
  turns: history.turns,
  getMessages: (query: chathistory.MessageQuery) => history.getMessages(query),
  context: chathistory.createChatContext(history),
})

const listMessagesBeforeLast = (chats: readonly Chat[], chatId: string) =>
  listEarlierMessages(chats.find((chat) => chat.id === chatId)?.turns.slice(0, -1) ?? [])

async function prepareTurn(
  source: {
    options: ChatsOptions
    chats: Ref<readonly Chat[]>
    archive: Archive | undefined
    history: Parameters<typeof reserveTurn>[0] | undefined
  },
  chatId: string,
  text: string,
  screen?: AgentScreenContext,
) {
  const { options, chats, archive, history } = source
  const spoken = listMessagesBeforeLast(chats.value, chatId)
  const previous = await readPrevious(archive, chats, chatId)
  if (!previous.ok) return previous
  const startedAt = options.clock.now()
  const model = await options.getModel()
  recordTiming('model-resolution', startedAt, options.clock.now())
  if (!model.ok) return asFailure(model.error)
  const question = addScreenContext(
    { text, chatId, vaultId: options.vaultId, model: model.value },
    screen,
  )
  if (!history) return asValue({ question: { ...question, earlier: spoken }, writer: undefined })
  const reserved = await reserveTurn(history, question, previous.value)
  if (!reserved.ok) return reserved
  const writer = reserved.value
  return asValue({ question: { ...question, runId: writer.runId, earlier: writer.earlier }, writer })
}

/** The chat a message goes to: the open one, else the last one where chats are not saved, else a new one. */
function getChatId(inChat: string | null, archive: Archive | undefined, last: string | null) {
  return inChat ?? (archive ? null : last) ?? crypto.randomUUID()
}

export function createTurnSender(
  options: ChatsOptions,
  chats: Ref<readonly Chat[]>,
  archive: Archive | undefined,
  answer: AnswerDisplay,
) {
  const { now, clock } = options
  const history = options.history && createContextualHistory(options.history)
  const running = createRunningAnswers(options.ask, history)
  let current: string | null = null
  let runs = 0

  const saveTurn = (chatId: string, text: string, turn: ChatTurn): void => {
    const updated = updateChat(chats.value, now, { chatId, text, turn })
    if (!archive) {
      chats.value = updated
      return
    }
    const chat = updated.find((entry) => entry.id === chatId)
    if (chat) archive.append(chat)
  }

  async function finish({ chatId, text, run, answered, saved, answerId }: {
    chatId: string
    text: string
    run: number
    answered: Result<Reply, string>
    saved: Result<undefined, chathistory.HistoryError> | undefined
    answerId: string | undefined
  }) {
    const reply = answered.ok ? answered.value : { text: answered.error, failure: answered.error }
    const result = withSaveError(reply, saved)
    const page = archive?.opened.value
    if (!archive || (page?.chatId === chatId && !page.hasLater)) {
      saveTurn(chatId, text, getReplyTurn(result, answerId, saved))
    }
    answer.settle(chatId, run, result)
    if (archive && saved?.ok) await archive.catalogue.load()
  }

  function rejectTurn(chatId: string, text: string, run: number, message: string) {
    if (archive) archive.catalogue.error.value = { code: 'chat_not_started', message }
    else saveTurn(chatId, text, { text: message, failure: message, isMine: false })
    answer.settle(chatId, run, { text: message })
  }

  const sendTo = async (
    text: string,
    inChat: string | null,
    snapshot: SendSnapshot,
  ): Promise<void> => {
    const { startedAt = clock.now(), screen } = snapshot
    const chatId = getChatId(inChat, archive, current)
    const run = (runs += 1)
    current = chatId
    if (!options.history) saveTurn(chatId, text, { isMine: true, text })
    answer.start(chatId, run, inChat === null)
    const selected = archive?.opened.value
    const prepared = await prepareTurn({ options, chats, archive, history }, chatId, text, screen)
    const readyAt = clock.now()
    recordTiming('request-ready', startedAt, readyAt)

    if (!prepared.ok) return rejectTurn(chatId, text, run, prepared.error)
    const { writer, question } = prepared.value
    if (writer && canShowQuestion(archive, inChat, selected))
      saveTurn(chatId, text, { isMine: true, text, messageId: writer.questionId })
    const measureFirstText = createFirstTextMeasurement(clock, startedAt, readyAt)
    const { answered, saved, isDeleted } = await running.answer(question, writer, (turn) => {
      measureFirstText(turn)
      answer.showTurn(chatId, run, turn)
    })
    recordTiming('total', startedAt, clock.now())
    await finish({ chatId, text, run, answered: getDisplayedReply(answered, writer?.getText()), saved, answerId: writer?.answerId })
    if (isDeleted) answer.drop(run)
  }

  return {
    sendTo,
    stopDeleted: running.stopDeleted,
    remember: (chatId: string): void => {
      current = chatId
    },
  }
}

function addScreenContext(
  question: Parameters<Ask>[0],
  screen?: AgentScreenContext,
): Parameters<Ask>[0] {
  return screen ? { ...question, screen } : question
}

function createFirstTextMeasurement(clock: Pick<Clock, 'now'>, startedAt: number, readyAt: number) {
  let hasText = false
  return (turn: LiveTurn): void => {
    if (hasText || turn.text.trim() === '') return
    hasText = true
    const firstTextAt = clock.now()
    recordTiming('first-text', startedAt, firstTextAt)
    recordTiming('response-first-text', readyAt, firstTextAt)
  }
}

function recordTiming(phase: string, start: number, end: number): void {
  const name = `numen.agent.${phase}`
  performance.clearMeasures(name)
  performance.measure(name, { start, end })
}
