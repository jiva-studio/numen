import { onBeforeUnmount, shallowRef, watch } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { ChatTurn } from '../lib/chat'
import type { ReplyIcon, ReplyMarks } from '../lib/replyIcons'
import { readConversation, readReply, type SavedReply } from './readConversation'

const COPIED_MS = 2000

/** The topic the feedback on a reply of the chat is stored under. */
const TOPIC = 'chat'

/** The reply the person rates. `onSent` is called once the rating is stored. */
interface RatedReply extends SavedReply {
  readonly topic: string
  readonly rating: 'up' | 'down'
  readonly readConversation: (maxBytes: number) => ReturnType<typeof readConversation>
  readonly onSent: () => void
}

/** What the icons act on: the chats as they are stored, and the clipboard. */
interface ReplyIconsDeps {
  readonly agent: {
    readonly createChatHistory: () => chathistory.ChatHistoryApi
    readonly copyText: (text: string) => Promise<Result<undefined, string>>
  }
  readonly device: { readonly timer: Timer }
}

/** The sheet that sends a rating. */
interface FeedbackSheet {
  readonly open: (reply: RatedReply) => void
  readonly close: () => void
}

/**
 * What the icons under the replies of the open chat do: copy a reply, or open the sheet that sends a rating of it. A
 * copied reply is marked for two seconds. A rating is marked once it was sent, and the marks are gone when the chat is
 * opened again.
 */
export function useReplyIcons(
  { agent, device }: ReplyIconsDeps,
  getChatId: () => string | null,
  feedback: FeedbackSheet,
  onFailure: (failure: ActionFailure) => void,
) {
  const history = agent.createChatHistory()
  const marks = shallowRef<ReadonlyMap<string, ReplyMarks>>(new Map())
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
      readConversation: (maxBytes) => readConversation(history, chatId, maxBytes),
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

  return { marks, onReplyIcon }
}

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
