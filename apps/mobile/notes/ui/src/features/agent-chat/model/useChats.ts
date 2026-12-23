import { computed, ref, shallowRef, type Ref } from 'vue'
import { reportFailure, runInBackground, type Clock } from '@numen/ui'
import type { Result } from '@numen/result'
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
 * The chats with the agent. A message sent in a chat adds to it; one sent elsewhere adds to the chat last spoken
 * in, or starts one, and its reply is shown in a card above the bar as it grows, until the card is opened or
 * dismissed. Dismissing the card does not stop the agent: its reply goes to the chat. A message the agent gives no
 * reply to gets the line that says why. Only the latest run shows its progress; a started chat gets an id no other
 * chat has, so the agent never resumes another conversation under it. Every reply that changed notes offers to undo its
 * run, in its chat and in the card while the card shows it: Undo goes away at once, and the reply stays with the line
 * that says which notes the undo gave back and which it kept, or why it failed while Undo is offered again.
 */
export function useChats(options: ChatsOptions) {
  const { ask, now, getModel, clock } = options
  const chats = ref<readonly Chat[]>(options.initial)
  const live = shallowRef<Live | null>(null)
  const shown = shallowRef<ShownAnswer | null>(null)
  let current: string | null = null
  let runs = 0

  const addTurns = (chatId: string, text: string, turns: readonly ChatTurn[]): void => {
    const exists = chats.value.some((chat) => chat.id === chatId)
    chats.value = exists
      ? chats.value.map((chat) =>
          chat.id === chatId ? { ...chat, when: now, turns: [...chat.turns, ...turns] } : chat,
        )
      : [{ id: chatId, title: getChatTitle(text), when: now, turns }, ...chats.value]
  }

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

  const sendTo = async (
    text: string,
    inChat: string | null,
    snapshot: SendSnapshot,
  ): Promise<void> => {
    const { startedAt = clock.now(), screen } = snapshot
    const chatId = inChat ?? current ?? crypto.randomUUID()
    const run = (runs += 1)
    current = chatId
    addTurns(chatId, text, [{ isMine: true, text }])
    const waiting: LiveTurn = { step: '', text: '', isRunning: true }
    live.value = { chatId, run, turn: waiting }
    shown.value = inChat === null ? { chatId, run, ...waiting } : null
    const modelStartedAt = clock.now()
    const model = await getModel()
    const readyAt = clock.now()
    recordTiming('model-resolution', modelStartedAt, readyAt)
    recordTiming('request-ready', startedAt, readyAt)

    const measureFirstText = createFirstTextMeasurement(clock, startedAt, readyAt)
    const answered = model.ok
      ? await ask(
          addScreenContext({ text, chatId, vaultId: options.vaultId, model: model.value }, screen),
          (turn) => {
            measureFirstText(turn)
            showTurn(chatId, run, turn)
          },
        )
      : model
    recordTiming('total', startedAt, clock.now())
    const reply = answered.ok ? answered.value : { text: answered.error }
    addTurns(chatId, text, [{ ...reply, isMine: false }])
    settle(chatId, run, reply)
  }

  return {
    chats,
    card: computed(() => shown.value && createCard(shown.value, chats.value)),
    live: computed(() => live.value),
    send: (text: string, inChat: string | null, snapshot: SendSnapshot = {}): void =>
      runInBackground(sendTo(text, inChat, snapshot), reportFailure),
    dismiss: (): void => {
      shown.value = null
    },
    undo: (run: string): void => runInBackground(undoReply(chats, run, options), reportFailure),
    remember: (chatId: string): void => {
      current = chatId
    },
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
