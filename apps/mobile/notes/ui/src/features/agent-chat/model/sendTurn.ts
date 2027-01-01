import type { Ref } from 'vue'
import { getNow, type Clock } from '@numen/ui'
import { asFailure, asValue, type Result } from '@numen/result'
import { chathistory } from '@numen/plugin-sdk/contracts'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import {
  type AgentModel,
  type AgentScreenContext,
  type Ask,
  type Chat,
  type ChatTurn,
  type LiveTurn,
  type Reply,
  type ReadRunReplies,
  type Undo,
} from '../lib/chat'
import { createTurnEnd } from './endTurn'
import { reserveTurn } from './saveTurn'
import { createAnswerTasks } from './createAnswerTasks'
import type { LastChat } from './createLastChat'
import { createFirstTextMeasurement, recordTiming } from './measureTurn'
import type { useChatArchive } from './useChatArchive'

/** What the chats are drawn from and talk to: the vault each message is put in, and the model it is put to. */
export interface ChatsOptions {
  readonly ask: Ask
  readonly now: string
  readonly vaultId: string
  readonly getModel: () => Promise<Result<AgentModel, string>>
  readonly clock: Pick<Clock, 'now'>
  readonly storage: DevicePreferences
  readonly undo: Undo
  readonly history: chathistory.ChatHistoryApi
  readonly readRunReplies: ReadRunReplies
  readonly onRejected: (text: string, reason?: string) => void
}

/**
 * The moment a message was sent and the screen at that moment. `startedAt` is on the monotonic clock, and `sentAt` in
 * milliseconds since the epoch.
 */
export interface SendSnapshot {
  readonly startedAt?: number
  readonly sentAt?: number
  readonly screen?: AgentScreenContext | undefined
}

export interface AnswerDisplay {
  start(chatId: string, run: number, isCard: boolean, text: string): void
  showTurn(chatId: string, run: number, turn: LiveTurn): void
  settle(chatId: string, run: number, reply: Reply): void
  drop(run: number): void
}

type Archive = ReturnType<typeof useChatArchive>
type MessageWindow = Archive['opened']['value']

/** How long after its last message a chat takes the messages sent outside a chat page. */
const CONTINUATION_MS = 30 * 60 * 1000

/** Where a message goes. A card shows the answer to a message sent outside a chat page. */
interface TurnTarget {
  readonly chatId: string
  readonly isCard: boolean
  readonly isNewChat: boolean
}

const createNewTarget = (): TurnTarget => ({
  chatId: crypto.randomUUID(),
  isCard: true,
  isNewChat: true,
})

function canShowQuestion(archive: Archive, target: TurnTarget, selected: MessageWindow) {
  const current = archive.opened.value
  if (target.isNewChat) return current === selected
  return current?.chatId === target.chatId && !current.hasLater
}

type PreviousTurns = Result<readonly ChatTurn[] | undefined, string>

async function readPageTurns(
  archive: Archive,
  chats: Ref<readonly Chat[]>,
  chatId: string,
): Promise<PreviousTurns> {
  const page = archive.opened.value
  const turns = chats.value.find((chat) => chat.id === chatId)?.turns ?? []
  if (page?.chatId === chatId && (page.hasLater || turns.at(-1)?.hasSaveError)) {
    const latest = await archive.open({ chatId })
    return latest.ok ? asValue(latest.value.turns) : latest
  }
  return asValue(turns)
}

async function readPrevious(
  archive: Archive,
  chats: Ref<readonly Chat[]>,
  target: TurnTarget,
  sentAt: number,
): Promise<PreviousTurns> {
  if (target.isNewChat) return asValue([])
  if (target.isCard) return archive.readLatest(target.chatId, sentAt - CONTINUATION_MS)
  return readPageTurns(archive, chats, target.chatId)
}

const createContextualHistory = (history: chathistory.ChatHistoryApi) => ({
  turns: history.turns,
  getMessages: (query: chathistory.MessageQuery) => history.getMessages(query),
  context: chathistory.createChatContext(history),
})

async function prepareTurn(
  source: {
    options: ChatsOptions
    history: Parameters<typeof reserveTurn>[0]
  },
  message: { chatId: string; text: string; screen: AgentScreenContext | undefined },
  previous: PreviousTurns,
) {
  const { options, history } = source
  const { chatId, text, screen } = message
  if (!previous.ok) return previous
  const startedAt = options.clock.now()
  const model = await options.getModel()
  recordTiming('model-resolution', startedAt, options.clock.now())
  if (!model.ok) return asFailure(model.error)
  const question = addScreenContext(
    { text, chatId, vaultId: options.vaultId, model: model.value },
    screen,
  )
  const reserved = await reserveTurn(history, question, previous.value?.at(-1))
  if (!reserved.ok) return reserved
  const writer = reserved.value
  return asValue({
    question: { ...question, runId: writer.runId, earlier: writer.earlier, savedTurn: writer.savedTurn },
    writer,
  })
}

export function createTurnSender(
  options: ChatsOptions,
  chats: Ref<readonly Chat[]>,
  archive: Archive,
  context: { readonly answer: AnswerDisplay; readonly lastChat: LastChat },
) {
  const { answer, lastChat } = context
  const { clock } = options
  const history = createContextualHistory(options.history)
  const tasks = createAnswerTasks(options.ask, history)
  let runs = 0

  const { saveTurn, finish, reject } = createTurnEnd(options, chats, archive, { answer, tasks })

  const moveToNewChat = (previousId: string, run: number): TurnTarget => {
    const target = createNewTarget()
    tasks.release(previousId, run)
    tasks.claim(target.chatId, run)
    lastChat.replace(previousId, target.chatId)
    answer.showTurn(target.chatId, run, { step: '', text: '', isRunning: true })
    return target
  }

  const sendTurn = async (
    text: string,
    requested: TurnTarget,
    snapshot: SendSnapshot & { readonly startedAt: number; readonly sentAt: number },
  ): Promise<void> => {
    const { startedAt, sentAt, screen } = snapshot
    const run = (runs += 1)
    if (!tasks.claim(requested.chatId, run)) return options.onRejected(text)
    lastChat.remember(requested.chatId)
    answer.start(requested.chatId, run, requested.isCard, text)
    const selected = archive.opened.value
    const previous = await readPrevious(archive, chats, requested, sentAt)
    const target = previous.ok && !previous.value ? moveToNewChat(requested.chatId, run) : requested
    const { chatId } = target
    const prepared = await prepareTurn({ options, history }, { chatId, text, screen }, previous)
    const readyAt = clock.now()
    recordTiming('request-ready', startedAt, readyAt)

    if (!prepared.ok) return reject(chatId, text, run, prepared.error)
    const { writer, question } = prepared.value
    if (canShowQuestion(archive, target, selected))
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

  const sendTo = async (
    text: string,
    inChat: string | null,
    snapshot: SendSnapshot,
  ): Promise<void> => {
    const sending = { startedAt: clock.now(), sentAt: getNow(), ...snapshot }
    const chatId = inChat ?? (await lastChat.read())
    const isCard = inChat === null
    const target = chatId ? { chatId, isCard, isNewChat: false } : createNewTarget()
    await sendTurn(text, target, sending)
  }

  return { sendTo, stopDeletedChats: tasks.stopDeletedChats, stopAnswers: tasks.stopAnswers }
}

function addScreenContext(
  question: Parameters<Ask>[0],
  screen?: AgentScreenContext,
): Parameters<Ask>[0] {
  return screen ? { ...question, screen } : question
}
