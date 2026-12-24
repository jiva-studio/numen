import type { Ref } from 'vue'
import type { Clock } from '@numen/ui'
import { asFailure, asValue, type Result } from '@numen/result'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import {
  getChatTitle,
  type AgentModel,
  type AgentScreenContext,
  type Ask,
  type Chat,
  type ChatTurn,
  type LiveTurn,
  type Reply,
  type Undo,
} from '../lib/chat'
import { WORDS } from '../words'
import type { ChatSearch } from '../lib/chatList'
import { reserveTurn } from './saveTurn'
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

async function prepareTurn(
  source: { options: ChatsOptions; chats: Ref<readonly Chat[]>; archive: Archive | undefined },
  chatId: string,
  text: string,
  screen?: AgentScreenContext,
) {
  const { options, chats, archive } = source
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
  if (!options.history) return asValue({ question, writer: undefined })
  const reserved = await reserveTurn(options.history, question, previous.value)
  if (!reserved.ok) return reserved
  const writer = reserved.value
  return asValue({ question: { ...question, runId: writer.runId }, writer })
}

function putTurn(turns: readonly ChatTurn[], next: ChatTurn) {
  const index = next.messageId ? turns.findIndex((turn) => turn.messageId === next.messageId) : -1
  if (index < 0) return [...turns, next]
  const updated = turns.slice()
  updated[index] = next
  return updated
}

function updateChat(
  chats: readonly Chat[],
  now: string,
  update: { chatId: string; text: string; turn: ChatTurn },
): readonly Chat[] {
  const { chatId, text, turn } = update
  const exists = chats.some((chat) => chat.id === chatId)
  return exists
    ? chats.map((chat) =>
        chat.id === chatId
          ? {
              ...chat,
              title: chat.turns.length ? chat.title : getChatTitle(text),
              when: now,
              turns: putTurn(chat.turns, turn),
            }
          : chat,
      )
    : [{ id: chatId, title: getChatTitle(text), when: now, turns: [turn] }, ...chats]
}

export function createTurnSender(
  options: ChatsOptions,
  chats: Ref<readonly Chat[]>,
  archive: Archive | undefined,
  answer: AnswerDisplay,
) {
  const { ask, now, clock } = options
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
    const reply = answered.ok ? answered.value : { text: answered.error }
    const result = withSaveError(reply, saved)
    const page = archive?.opened.value
    if (!archive || (page?.chatId === chatId && !page.hasLater)) {
      saveTurn(chatId, text, getReplyTurn(result, answerId, saved))
    }
    answer.settle(chatId, run, result)
    if (archive && saved?.ok) await archive.catalogue.load()
  }

  function getChatId(inChat: string | null): string {
    return inChat ?? (archive ? null : current) ?? crypto.randomUUID()
  }

  function rejectTurn(chatId: string, text: string, run: number, message: string) {
    if (archive) archive.catalogue.error.value = { code: 'chat_not_started', message }
    else saveTurn(chatId, text, { text: message, isMine: false })
    answer.settle(chatId, run, { text: message })
  }

  const sendTo = async (
    text: string,
    inChat: string | null,
    snapshot: SendSnapshot,
  ): Promise<void> => {
    const { startedAt = clock.now(), screen } = snapshot
    const chatId = getChatId(inChat)
    const run = (runs += 1)
    current = chatId
    if (!options.history) saveTurn(chatId, text, { isMine: true, text })
    answer.start(chatId, run, inChat === null)
    const selected = archive?.opened.value
    const prepared = await prepareTurn({ options, chats, archive }, chatId, text, screen)
    const readyAt = clock.now()
    recordTiming('request-ready', startedAt, readyAt)

    if (!prepared.ok) return rejectTurn(chatId, text, run, prepared.error)
    const { writer, question } = prepared.value
    if (writer && canShowQuestion(archive, inChat, selected))
      saveTurn(chatId, text, { isMine: true, text, messageId: writer.questionId })
    const measureFirstText = createFirstTextMeasurement(clock, startedAt, readyAt)
    const answered = await ask(question, (turn) => {
      measureFirstText(turn)
      answer.showTurn(chatId, run, turn)
      if (turn.isRunning) writer?.remember(turn.text)
    })
    const saved = await writer?.finish(answered)
    recordTiming('total', startedAt, clock.now())
    await finish({ chatId, text, run, answered: getDisplayedReply(answered, writer?.getText()), saved, answerId: writer?.answerId })
  }

  return {
    sendTo,
    remember: (chatId: string): void => {
      current = chatId
    },
  }
}

function getReplyTurn(
  result: Reply,
  answerId: string | undefined,
  saved: Result<undefined, chathistory.HistoryError> | undefined,
): ChatTurn {
  return {
    ...result,
    isMine: false,
    ...(answerId ? { messageId: answerId } : {}),
    ...(saved && !saved.ok ? { hasSaveError: true } : {}),
  }
}

function getDisplayedReply(answered: Result<Reply, string>, partial?: string): Result<Reply, string> {
  if (answered.ok || !partial) return answered
  return asValue({ text: [partial, answered.error].filter(Boolean).join('\n') })
}

function withSaveError(reply: Reply, saved?: Result<undefined, chathistory.HistoryError>): Reply {
  if (!saved || saved.ok) return reply
  return {
    ...reply,
    text: [reply.text, WORDS.chatSaveFailed, saved.error.message].filter(Boolean).join('\n'),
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
