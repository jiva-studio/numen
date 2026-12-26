import type { Ref } from 'vue'
import type { Clock } from '@numen/ui'
import { asFailure, asValue, type Result } from '@numen/result'
import { chathistory } from '@numen/plugin-sdk/contracts'
import {
  type AgentModel,
  type AgentScreenContext,
  type Ask,
  type Chat,
  type LiveTurn,
  type Reply,
  type ReadRunReplies,
  type Undo,
} from '../lib/chat'
import { createTurnEnd } from './endTurn'
import type { ChatSearch } from '../lib/chatList'
import { reserveTurn } from './saveTurn'
import { createAnswerTasks } from './createAnswerTasks'
import { createFirstTextMeasurement, recordTiming } from './measureTurn'
import type { useChatArchive } from './useChatArchive'

/** What the chats are drawn from and talk to: the vault each message is put in, and the model it is put to. */
export interface ChatsOptions {
  readonly ask: Ask
  readonly now: string
  readonly vaultId: string
  readonly getModel: () => Promise<Result<AgentModel, string>>
  readonly clock: Pick<Clock, 'now'>
  readonly undo: Undo
  readonly history: chathistory.ChatHistoryApi
  readonly searchHistory?: ChatSearch | undefined
  readonly readRunReplies: ReadRunReplies
  readonly onRejected: (text: string, reason?: string) => void
}

export interface SendSnapshot {
  readonly startedAt?: number
  readonly screen?: AgentScreenContext | undefined
}

export interface AnswerDisplay {
  start(chatId: string, run: number, isCard: boolean): void
  showTurn(chatId: string, run: number, turn: LiveTurn): void
  settle(chatId: string, run: number, reply: Reply): void
  drop(run: number): void
}

type Archive = ReturnType<typeof useChatArchive>
type MessageWindow = Archive['opened']['value']

function canShowQuestion(archive: Archive, inChat: string | null, selected: MessageWindow) {
  const current = archive.opened.value
  return inChat === null ? current === selected : current?.chatId === inChat && !current.hasLater
}

async function readPrevious(archive: Archive, chats: Ref<readonly Chat[]>, chatId: string) {
  const page = archive.opened.value
  const previous = chats.value.find((chat) => chat.id === chatId)?.turns.at(-1)
  if (page?.chatId === chatId && (page.hasLater || previous?.hasSaveError)) {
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

async function prepareTurn(
  source: {
    options: ChatsOptions
    chats: Ref<readonly Chat[]>
    archive: Archive
    history: Parameters<typeof reserveTurn>[0]
  },
  chatId: string,
  text: string,
  screen?: AgentScreenContext,
) {
  const { options, chats, archive, history } = source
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
  const reserved = await reserveTurn(history, question, previous.value)
  if (!reserved.ok) return reserved
  const writer = reserved.value
  return asValue({
    question: { ...question, runId: writer.runId, earlier: writer.earlier },
    writer,
  })
}

export function createTurnSender(
  options: ChatsOptions,
  chats: Ref<readonly Chat[]>,
  archive: Archive,
  answer: AnswerDisplay,
) {
  const { clock } = options
  const history = createContextualHistory(options.history)
  const tasks = createAnswerTasks(options.ask, history)
  let runs = 0

  const { saveTurn, finish, reject } = createTurnEnd(options, chats, archive, { answer, tasks })

  const sendTo = async (
    text: string,
    inChat: string | null,
    snapshot: SendSnapshot,
  ): Promise<void> => {
    const { startedAt = clock.now(), screen } = snapshot
    const chatId = inChat ?? crypto.randomUUID()
    const run = (runs += 1)
    if (!tasks.claim(chatId, run)) return options.onRejected(text)
    answer.start(chatId, run, inChat === null)
    const selected = archive.opened.value
    const prepared = await prepareTurn({ options, chats, archive, history }, chatId, text, screen)
    const readyAt = clock.now()
    recordTiming('request-ready', startedAt, readyAt)

    if (!prepared.ok) return reject(chatId, text, run, prepared.error)
    const { writer, question } = prepared.value
    if (canShowQuestion(archive, inChat, selected))
      saveTurn(chatId, text, { isMine: true, text, messageId: writer.questionId })
    const measureFirstText = createFirstTextMeasurement(clock, startedAt, readyAt)
    const { answered, saved, isDeleted } = await tasks.answer(question, writer, (turn) => {
      measureFirstText(turn)
      answer.showTurn(chatId, run, turn)
    })
    recordTiming('total', startedAt, clock.now())
    await finish({ chatId, text, run, answered, saved, writer })
    if (isDeleted) answer.drop(run)
  }

  return { sendTo, stopDeletedChats: tasks.stopDeletedChats }
}

function addScreenContext(
  question: Parameters<Ask>[0],
  screen?: AgentScreenContext,
): Parameters<Ask>[0] {
  return screen ? { ...question, screen } : question
}
