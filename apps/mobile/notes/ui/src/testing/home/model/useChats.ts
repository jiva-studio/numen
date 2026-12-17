import { computed, ref, shallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { getChatTitle, type Ask, type ChatTurn, type HomeChat } from '../lib/home'

/** A reply the agent just gave outside its chat: the chat and the turn. */
interface Answer {
  readonly chatId: string
  readonly at: number
}

/**
 * The chats with the agent. A message sent in a chat adds to it; one sent elsewhere adds to the
 * chat last spoken in, or starts one, and its reply is offered as an answer above the bar until it
 * is opened or dismissed. A thing the agent did can be undone.
 */
export function useChats(initial: readonly HomeChat[], ask: Ask, now: string) {
  const chats = ref<readonly HomeChat[]>(initial)
  const answer = shallowRef<Answer | null>(null)
  let current: string | null = null
  let started = 0

  const answerTurn = computed(() => {
    const shown = answer.value
    if (shown === null) return null
    return chats.value.find((chat) => chat.id === shown.chatId)?.turns[shown.at] ?? null
  })

  const addTurns = (chatId: string, text: string, turns: readonly ChatTurn[]): void => {
    const exists = chats.value.some((chat) => chat.id === chatId)
    chats.value = exists
      ? chats.value.map((chat) =>
          chat.id === chatId ? { ...chat, when: now, turns: [...chat.turns, ...turns] } : chat,
        )
      : [{ id: chatId, title: getChatTitle(text), when: now, turns }, ...chats.value]
  }

  const sendTo = async (text: string, inChat: string | null): Promise<void> => {
    const chatId = inChat ?? current ?? `started-${(started += 1)}`
    current = chatId
    addTurns(chatId, text, [{ isMine: true, text }])
    const reply = await ask(text)
    addTurns(chatId, text, [{ ...reply, isMine: false }])
    const lastIndex = (chats.value.find((chat) => chat.id === chatId)?.turns.length ?? 1) - 1
    answer.value = inChat === null ? { chatId, at: lastIndex } : null
  }

  return {
    chats,
    answer,
    answerTurn,
    send: (text: string, inChat: string | null): void =>
      runInBackground(sendTo(text, inChat), reportFailure),
    undo: (chatId: string, at: number): void => {
      chats.value = chats.value.map((chat) =>
        chat.id === chatId
          ? {
              ...chat,
              turns: chat.turns.map((turn, index) =>
                index === at ? { ...turn, isUndone: true } : turn,
              ),
            }
          : chat,
      )
      answer.value = null
    },
    dismiss: (): void => {
      answer.value = null
    },
    remember: (chatId: string): void => {
      current = chatId
    },
  }
}
