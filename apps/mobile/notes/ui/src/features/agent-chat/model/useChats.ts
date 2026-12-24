import { computed, ref, shallowRef, type Ref } from 'vue'
import { reportFailure, runInBackground, type Clock } from '@numen/ui'
import { asFailure, asValue, type Result } from '@numen/result'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import {
  findRunReply,
  getChatTitle,
  getReplyActions,
  getReplyLine,
  getUndoneText,
  setRunUndo,
  type AgentModel,
  type AgentScreenContext,
  type Ask,
  type Chat,
  type ChatTurn,
  type LiveTurn,
  type Reply,
  type ReplyAction,
  type Undo,
} from '../lib/chat'
import { WORDS } from '../words'
import { reserveTurn } from './saveTurn'
import { useChatArchive } from './useChatArchive'

/** The answer above the bar: the chat it belongs to, its progress, and the run of the agent that changed notes, if any. */
interface ShownAnswer extends LiveTurn {
  readonly chatId: string
  readonly run: number
  readonly agentRun?: string
}

/** The card above the bar: the answer, what the person can do with it, and the line that says how its undo went. */
interface Card extends ShownAnswer {
  readonly actions: readonly ReplyAction[]
  readonly note?: string | undefined
}

/** What the chats are drawn from and talk to: the vault each message is put in, and the model it is put to. */
interface ChatsOptions {
  readonly initial: readonly Chat[]
  readonly ask: Ask
  readonly now: string
  readonly vaultId: string
  readonly getModel: () => Promise<Result<AgentModel, string>>
  readonly clock: Pick<Clock, 'now'>
  readonly undo: Undo
  readonly history?: chathistory.ChatHistoryApi
}

/** The reply the agent is giving now, the chat it goes to, and the run it is of. */
interface Live {
  readonly chatId: string
  readonly run: number
  readonly turn: LiveTurn
}

interface SendSnapshot {
  readonly startedAt?: number
  readonly screen?: AgentScreenContext | undefined
}

/**
 * An archived question is reserved before dispatch. The answer card and the chat share its run.
 * Each new question outside a saved chat starts its own conversation.
 */
export function useChats(options: ChatsOptions) {
  const chats = ref<readonly Chat[]>(options.initial)
  const archive = options.history ? useChatArchive(options.history, chats) : undefined
  const live = shallowRef<Live | null>(null)
  const shown = shallowRef<ShownAnswer | null>(null)
  const isShownOn = (run: number): boolean => shown.value !== null && shown.value.run === run

  const showTurn = (chatId: string, run: number, turn: LiveTurn): void => {
    if (live.value?.run === run) live.value = { chatId, run, turn }
    if (isShownOn(run)) shown.value = { chatId, run, ...turn }
  }

  const settle = (chatId: string, run: number, reply: Reply): void => {
    if (live.value?.run === run) live.value = null
    if (isShownOn(run))
      shown.value = {
        chatId,
        run,
        step: '',
        text: getReplyLine(reply),
        isRunning: false,
        ...(reply.run ? { agentRun: reply.run } : {}),
      }
  }

  const start = (chatId: string, run: number, isCard: boolean) => {
    const waiting: LiveTurn = { step: '', text: '', isRunning: true }
    live.value = { chatId, run, turn: waiting }
    shown.value = isCard ? { chatId, run, ...waiting } : null
  }
  const sender = createTurnSender(options, chats, archive, { start, showTurn, settle })

  return {
    chats,
    archive,
    card: computed(() => shown.value && createCard(shown.value, chats.value)),
    live: computed(() => live.value),
    send: (text: string, inChat: string | null, snapshot: SendSnapshot = {}): void =>
      runInBackground(sender.sendTo(text, inChat, snapshot), reportFailure),
    dismiss: (): void => {
      shown.value = null
    },
    undo: (run: string): void => runInBackground(undoReply(chats, run, options), reportFailure),
    remember: sender.remember,
  }
}

interface AnswerDisplay {
  start(chatId: string, run: number, isCard: boolean): void
  showTurn(chatId: string, run: number, turn: LiveTurn): void
  settle(chatId: string, run: number, reply: Reply): void
}

function createTurnSender(
  options: ChatsOptions,
  chats: Ref<readonly Chat[]>,
  archive: ReturnType<typeof useChatArchive> | undefined,
  answer: AnswerDisplay,
) {
  const { ask, now, getModel, clock } = options
  let current: string | null = null
  let runs = 0

  const addTurns = (chatId: string, text: string, turns: readonly ChatTurn[]): void => {
    const exists = chats.value.some((chat) => chat.id === chatId)
    chats.value = exists
      ? chats.value.map((chat) =>
          chat.id === chatId
            ? {
                ...chat,
                title: chat.turns.length ? chat.title : getChatTitle(text),
                when: now,
                turns: [...chat.turns, ...turns],
              }
            : chat,
        )
      : [{ id: chatId, title: getChatTitle(text), when: now, turns }, ...chats.value]
  }

  async function readPrevious(chatId: string) {
    const page = archive?.opened.value
    if (archive && page?.chat.chatId === chatId && page.hasLater) {
      const latest = await archive.open({ chatId })
      if (!latest.ok) return asFailure(latest.error)
    }
    return asValue(chats.value.find((chat) => chat.id === chatId)?.turns.at(-1))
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
    addTurns(chatId, text, [
      { ...result, isMine: false, ...(answerId ? { messageId: answerId } : {}) },
    ])
    answer.settle(chatId, run, result)
    if (archive && saved?.ok) await archive.catalogue.load()
  }

  async function prepare(chatId: string, text: string, screen?: AgentScreenContext) {
    const previous = await readPrevious(chatId)
    if (!previous.ok) return previous
    const startedAt = clock.now()
    const model = await getModel()
    recordTiming('model-resolution', startedAt, clock.now())
    if (!model.ok) return asFailure(model.error)
    const question = addScreenContext(
      { text, chatId, vaultId: options.vaultId, model: model.value },
      screen,
    )
    if (!options.history) return asValue({ question, writer: undefined })
    const reserved = await reserveTurn(options.history, question, previous.value)
    if (!reserved.ok) return reserved
    const writer = reserved.value
    addTurns(chatId, text, [{ isMine: true, text, messageId: writer.questionId }])
    return asValue({ question: { ...question, runId: writer.runId }, writer })
  }

  const sendTo = async (
    text: string,
    inChat: string | null,
    snapshot: SendSnapshot,
  ): Promise<void> => {
    const { startedAt = clock.now(), screen } = snapshot
    const chatId = inChat ?? (archive ? null : current) ?? crypto.randomUUID()
    const run = (runs += 1)
    current = chatId
    if (!options.history) addTurns(chatId, text, [{ isMine: true, text }])
    answer.start(chatId, run, inChat === null)
    const prepared = await prepare(chatId, text, screen)
    const readyAt = clock.now()
    recordTiming('request-ready', startedAt, readyAt)

    if (!prepared.ok) {
      const reply = { text: prepared.error }
      if (archive) archive.catalogue.error.value = { code: 'chat_not_started', message: prepared.error }
      else addTurns(chatId, text, [{ ...reply, isMine: false }])
      answer.settle(chatId, run, reply)
      return
    }
    const { writer, question } = prepared.value
    const measureFirstText = createFirstTextMeasurement(clock, startedAt, readyAt)
    const answered = await ask(question, (turn) => {
      measureFirstText(turn)
      answer.showTurn(chatId, run, turn)
      if (turn.isRunning) writer?.append(turn.text)
    })
    const saved = await writer?.finish(answered)
    recordTiming('total', startedAt, clock.now())
    await finish({ chatId, text, run, answered, saved, answerId: writer?.answerId })
  }

  return {
    sendTo,
    remember: (chatId: string): void => {
      current = chatId
    },
  }
}
function withSaveError(reply: Reply, saved?: Result<undefined, chathistory.HistoryError>): Reply {
  if (!saved || saved.ok) return reply
  return {
    ...reply,
    text: [reply.text, WORDS.chatSaveFailed, saved.error.message].filter(Boolean).join('\n'),
  }
}

async function undoReply(
  chats: Ref<readonly Chat[]>,
  run: string,
  options: Pick<ChatsOptions, 'undo' | 'vaultId'>,
): Promise<void> {
  const reply = findRunReply(chats.value, run)
  if (!reply || !getReplyActions(reply).includes('undo')) return
  chats.value = setRunUndo(chats.value, run, { ...reply.undo, isOffered: false })
  const undone = await options.undo(options.vaultId, run)
  const undo = undone.ok
    ? { isOffered: false, note: getUndoneText(undone.value, WORDS) }
    : { isOffered: true, note: undone.error }
  chats.value = setRunUndo(chats.value, run, undo)
}

function createCard(answer: ShownAnswer, chats: readonly Chat[]): Card {
  const { chatId, run, step, text, isRunning, agentRun = '' } = answer
  const reply = agentRun === '' ? undefined : findRunReply(chats, agentRun)
  const actions = reply ? getReplyActions(reply) : []
  return { chatId, run, step, text, isRunning, agentRun, actions, note: reply?.undo?.note }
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
