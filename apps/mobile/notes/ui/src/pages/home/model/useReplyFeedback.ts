import { onBeforeUnmount, shallowRef, watch } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import {
  readConversation,
  readReply,
  type ChatHistoryApi,
  type ChatTurn,
  type ReplyIcon,
  type ReplyMarks,
} from '@/features/agent-chat'
import { FEEDBACK_LIMITS, useFeedback, type FeedbackApi } from '@/features/feedback'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

const COPIED_MS = 2000

/** The topic the feedback on a reply of the chat is stored under. */
const TOPIC = 'chat'

/** What the home screen has for the replies: the chats as they are stored, the clipboard, and where feedback goes. */
interface ReplyFeedbackDeps {
  readonly agent: {
    readonly createChatHistory: () => ChatHistoryApi
    readonly copyText: (text: string) => Promise<Result<undefined, string>>
    readonly feedback: FeedbackApi
  }
  readonly device: { readonly timer: Timer }
}

/**
 * What the icons under the replies of the open chat do: copy a reply, or open the sheet that sends a rating of it. A
 * rating is marked once it was sent, and the marks are gone when the chat is opened again.
 */
export function useReplyFeedback(
  { agent, device }: ReplyFeedbackDeps,
  getChatId: () => string | null,
  onFailure: (failure: ActionFailure) => void,
) {
  const history = agent.createChatHistory()
  const marks = shallowRef<ReadonlyMap<string, ReplyMarks>>(new Map())
  const feedback = useFeedback(agent.feedback)
  const copied = useCopiedMark(device.timer, mark)

  function mark(messageId: string, next: ReplyMarks): void {
    marks.value = new Map(marks.value).set(messageId, { ...marks.value.get(messageId), ...next })
  }

  watch(getChatId, () => {
    copied.clear()
    marks.value = new Map()
    feedback.close()
  })

  async function copy(messageId: string, text: string): Promise<void> {
    const chatId = getChatId()
    const answer = await agent.copyText(text)
    if (!answer.ok) onFailure({ title: t('chat.copyFailed'), reason: answer.error })
    else if (chatId === getChatId()) copied.show(messageId)
  }

  async function rate(messageId: string, rating: 'up' | 'down'): Promise<void> {
    const chatId = getChatId()
    if (!chatId) return
    const saved = await readReply(history, chatId, messageId)
    if (chatId !== getChatId()) return
    if (!saved.ok) {
      onFailure({ title: t('chat.replyNotRead'), reason: saved.error })
      return
    }
    feedback.open({
      topic: TOPIC,
      rating,
      ...saved.value,
      readConversation: () => readConversation(history, chatId, FEEDBACK_LIMITS.conversation),
      onSent: () => {
        if (chatId === getChatId()) mark(messageId, { rating })
      },
    })
  }

  function onReplyIcon(icon: ReplyIcon, { messageId, replyText }: ChatTurn): void {
    if (!messageId || !replyText) return
    runInBackground(
      icon === 'copy' ? copy(messageId, replyText) : rate(messageId, icon),
      reportFailure,
    )
  }

  return { marks, feedback, onReplyIcon }
}

/** Marks the reply that was copied for two seconds. */
function useCopiedMark(timer: Timer, mark: (messageId: string, next: ReplyMarks) => void) {
  let shown: { readonly messageId: string; readonly handle: number } | undefined

  function clear(): void {
    if (!shown) return
    timer.stop(shown.handle)
    mark(shown.messageId, { isCopied: false })
    shown = undefined
  }

  function show(messageId: string): void {
    clear()
    mark(messageId, { isCopied: true })
    shown = { messageId, handle: timer.start(clear, COPIED_MS) }
  }

  onBeforeUnmount(clear)
  return { show, clear }
}
