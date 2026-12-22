import { computed, ref, shallowRef, type ShallowRef } from 'vue'
import { reportFailure, runInBackground, type Clock } from '@numen/ui'
import type { Result } from '@numen/result'
import {
  getChatTitle,
  getUndoneText,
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

/**
 * The card above the bar: the chat it belongs to, the step the agent runs, its text, whether it still works, and the
 * run of the agent it can undo, if any, and `note` is the line that says how its undo went.
 */
interface Card extends LiveTurn {
  readonly chatId: string
  readonly run: number
  readonly agentRun?: string
  readonly note?: string
}

/** What the chats are drawn from and talk to: the vault each message is put in, and the model it is put to. */
interface ChatsOptions {
  readonly initial: readonly Chat[]
  readonly ask: Ask
  readonly now: string
  readonly vaultId: string
  readonly getModel: () => Promise<Result<AgentModel, string>>
  readonly clock: Pick<Clock, 'now'>
  readonly undo?: Undo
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
 * chat has, so the agent never resumes another conversation under it. A card of a reply that changed notes offers to
 * undo its run: Undo goes away at once, and the card keeps its reply and says which notes it undid and which it kept,
 * or why it failed while offering Undo again. A card replaced in the meantime is left as it is.
 */
export function useChats(options: ChatsOptions) {
  const { ask, now, getModel, clock } = options
  const chats = ref<readonly Chat[]>(options.initial)
  const live = shallowRef<Live | null>(null)
  const shown = shallowRef<Card | null>(null)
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
        text: reply.text || (reply.action ?? ''),
        isRunning: false,
        ...(reply.run && options.undo ? { agentRun: reply.run } : {}),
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
    card: computed(() => shown.value),
    live: computed(() => live.value),
    send: (text: string, inChat: string | null, snapshot: SendSnapshot = {}): void =>
      runInBackground(sendTo(text, inChat, snapshot), reportFailure),
    dismiss: (): void => {
      shown.value = null
    },
    undo: (): void => runInBackground(undoCard(shown, options), reportFailure),
    remember: (chatId: string): void => {
      current = chatId
    },
  }
}

async function undoCard(
  shown: ShallowRef<Card | null>,
  options: Pick<ChatsOptions, 'undo' | 'vaultId'>,
): Promise<void> {
  const card = shown.value
  if (!card?.agentRun || !options.undo) return
  const { agentRun, ...rest } = card
  shown.value = rest
  const isReplaced = (): boolean => shown.value?.run !== card.run
  const undone = await options.undo(options.vaultId, agentRun)
  if (isReplaced()) return
  shown.value = undone.ok
    ? { ...rest, note: getUndoneText(undone.value, WORDS) }
    : { ...card, note: undone.error }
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
