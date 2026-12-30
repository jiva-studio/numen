import { computed, type Ref } from 'vue'
import type { useChats } from '@/features/agent-chat'
import { findPageChat, type HomePage } from '../lib/home'

/** The chat open on the page, with the reply the agent is giving now in it. */
export function useChatPage(
  talk: ReturnType<typeof useChats>,
  shown: Readonly<Ref<HomePage | null>>,
) {
  return computed(() => {
    const page = shown.value
    if (page?.kind !== 'chat') return undefined
    const chat = findPageChat(talk.chats.value, page)
    if (!chat) return undefined
    const opened = talk.archive.opened.value
    const messages = opened?.chatId === chat.id ? opened : undefined
    const live = talk.answers.live.value
    return {
      chat,
      live: live?.chatId === chat.id ? live.turn : null,
      target: page.target,
      hasEarlier: messages?.hasEarlier,
      hasLater: messages?.hasLater,
    }
  })
}
