import { reactive, readonly, watch } from 'vue'
import type { Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { cutText } from '@/shared/lib/utf8'
import {
  FEEDBACK_LIMITS,
  type Conversation,
  type FeedbackApi,
  type FeedbackDraft,
  type FeedbackItem,
} from '../lib/feedback'

const cutPassage = (text: string): string => cutText(text, FEEDBACK_LIMITS.passage)

/**
 * The feedback the person fills in: a comment, and the conversation once they add it. What is sent keeps one id, so a
 * retry stores nothing twice. A failed send keeps the form and says why in `status.failure`.
 */
export function createFeedbackForm(api: FeedbackApi, draft: FeedbackDraft, onClose: () => void) {
  const passages = {
    question: cutPassage(draft.question),
    reply: cutPassage(draft.reply),
    model: cutText(draft.model, FEEDBACK_LIMITS.label),
  }
  const id = crypto.randomUUID()
  const fields = reactive({ comment: '', hasConversation: false })
  const status = reactive<{ isSending: boolean; isTrimmed: boolean; failure: ActionFailure | null }>({
    isSending: false,
    isTrimmed: false,
    failure: null,
  })
  let conversation: Promise<Result<Conversation, string>> | undefined

  async function readConversation(): Promise<Result<Conversation, string>> {
    conversation ??= draft.readConversation(FEEDBACK_LIMITS.conversation)
    const read = await conversation
    if (read.ok) status.isTrimmed = read.value.isTrimmed
    else {
      conversation = undefined
      fields.hasConversation = false
      status.failure = { title: t('feedback.conversationNotRead'), reason: read.error }
    }
    return read
  }

  watch(
    () => fields.hasConversation,
    (isAdded) => isAdded && runInBackground(readConversation(), reportFailure),
  )

  async function createItem(): Promise<FeedbackItem | undefined> {
    const comment = fields.comment.trim()
    const read = fields.hasConversation ? await readConversation() : undefined
    if (read && !read.ok) return undefined
    return {
      id,
      topic: draft.topic,
      rating: draft.rating,
      comment,
      question: passages.question,
      reply: passages.reply,
      model: passages.model,
      conversation: read?.value.text,
    }
  }

  async function sendItem(): Promise<void> {
    status.failure = null
    const item = await createItem()
    if (!item) return
    const sent = await api.send(item)
    if (!sent.ok) {
      status.failure = { title: t('feedback.failed'), reason: sent.error }
      return
    }
    draft.onSent()
    onClose()
  }

  async function send(): Promise<void> {
    if (status.isSending) return
    status.isSending = true
    try {
      await sendItem()
    } finally {
      status.isSending = false
    }
  }

  return {
    rating: draft.rating,
    passages,
    device: api.device,
    fields,
    status: readonly(status),
    send: (): void => runInBackground(send(), reportFailure),
  }
}

export type FeedbackForm = ReturnType<typeof createFeedbackForm>
