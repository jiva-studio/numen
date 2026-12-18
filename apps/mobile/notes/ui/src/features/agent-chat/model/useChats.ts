import { computed, ref, shallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import {
  getChatTitle,
  type AgentModel,
  type Ask,
  type Chat,
  type ChatTurn,
  type LiveTurn,
  type Reply,
} from '../lib/chat'

/** The card above the bar: the chat it belongs to, the step the agent runs, its text, and whether it still works. */
interface Card extends LiveTurn {
  readonly chatId: string
}

/** The reply the agent is giving now, and the chat it goes to. */
interface Live {
  readonly chatId: string
  readonly turn: LiveTurn
}

/**
 * The chats with the agent. A message sent in a chat adds to it; one sent elsewhere adds to the chat last spoken
 * in, or starts one, and its reply is shown in a card above the bar as it grows, until the card is opened or
 * dismissed. Dismissing the card does not stop the agent: its reply goes to the chat. A message the agent gives no
 * reply to gets the line that says why. `getModel` gives the model each message is put to.
 */
export function useChats(
  initial: readonly Chat[],
  ask: Ask,
  now: string,
  getModel: () => Promise<AgentModel | null>,
) {
  const chats = ref<readonly Chat[]>(initial)
  const live = shallowRef<Live | null>(null)
  const shown = shallowRef<Card | null>(null)
  let current: string | null = null
  let started = 0

  const addTurns = (chatId: string, text: string, turns: readonly ChatTurn[]): void => {
    const exists = chats.value.some((chat) => chat.id === chatId)
    chats.value = exists
      ? chats.value.map((chat) =>
          chat.id === chatId ? { ...chat, when: now, turns: [...chat.turns, ...turns] } : chat,
        )
      : [{ id: chatId, title: getChatTitle(text), when: now, turns }, ...chats.value]
  }

  const isShownOn = (chatId: string): boolean =>
    shown.value !== null && shown.value.chatId === chatId

  const showTurn = (chatId: string, isOnCard: boolean, turn: LiveTurn): void => {
    live.value = { chatId, turn }
    if (isOnCard && isShownOn(chatId)) shown.value = { chatId, ...turn }
  }

  const settle = (chatId: string, isOnCard: boolean, reply: Reply): void => {
    if (live.value !== null && live.value.chatId === chatId) live.value = null
    if (isOnCard && isShownOn(chatId))
      shown.value = { chatId, step: '', text: reply.text || (reply.action ?? ''), isRunning: false }
  }

  const sendTo = async (text: string, inChat: string | null): Promise<void> => {
    const chatId = inChat ?? current ?? `started-${(started += 1)}`
    const isOnCard = inChat === null
    current = chatId
    addTurns(chatId, text, [{ isMine: true, text }])
    const waiting: LiveTurn = { step: '', text: '', isRunning: true }
    live.value = { chatId, turn: waiting }
    shown.value = isOnCard ? { chatId, ...waiting } : null
    const answered = await ask({ text, chatId, model: await getModel() }, (turn) =>
      showTurn(chatId, isOnCard, turn),
    )
    const reply = answered.ok ? answered.value : { text: answered.error }
    addTurns(chatId, text, [{ ...reply, isMine: false }])
    settle(chatId, isOnCard, reply)
  }

  return {
    chats,
    card: computed(() => shown.value),
    live: computed(() => live.value),
    send: (text: string, inChat: string | null): void =>
      runInBackground(sendTo(text, inChat), reportFailure),
    dismiss: (): void => {
      shown.value = null
    },
    remember: (chatId: string): void => {
      current = chatId
    },
  }
}
