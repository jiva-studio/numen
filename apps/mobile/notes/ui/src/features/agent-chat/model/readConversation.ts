import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import { cutText, getByteLength } from '@/shared/lib/utf8'

type History = Pick<chathistory.ChatHistoryApi, 'getMessages'>

/** A reply as the history holds it: the question it answers, and the model that gave it. */
export interface SavedReply {
  readonly question: string
  readonly reply: string
  readonly model: string
}

const PAGE_SIZE = 20
const SEPARATOR = '\n\n'
const SPEAKERS = { user: 'User', assistant: 'Assistant' } as const

/** Reads a saved reply with its question, or resolves to the line that says why it cannot. */
export async function readReply(
  history: History,
  chatId: string,
  messageId: string,
): Promise<Result<SavedReply, string>> {
  const page = await history.getMessages({ chatId, messageId, limit: PAGE_SIZE })
  if (!page.ok) return asFailure(page.error.message)
  const { messages } = page.value
  const answer = messages.find((one) => one.messageId === messageId)
  if (!answer) return asFailure(t('chat.chatUnavailable'))
  const question = messages.find((one) => one.role === 'user' && one.runId === answer.runId)
  return asValue({ question: question?.text ?? '', reply: answer.text, model: answer.model })
}

/** Calls `take` with the messages of the chat, the last one first, until it returns false. */
async function visitMessages(
  history: History,
  chatId: string,
  take: (message: chathistory.SavedMessage) => boolean,
): Promise<Result<undefined, string>> {
  let query: chathistory.MessageQuery | undefined = { chatId, limit: PAGE_SIZE }
  while (query) {
    const page: Awaited<ReturnType<History['getMessages']>> = await history.getMessages(query)
    if (!page.ok) return asFailure(page.error.message)
    const { messages, hasEarlier } = page.value
    if (![...messages].reverse().every(take)) break
    const first = messages.at(0)
    query = hasEarlier && first ? { chatId, limit: PAGE_SIZE, beforeId: first.messageId } : undefined
  }
  return asValue(undefined)
}

/**
 * Reads the whole chat as text of at most `maxBytes` in UTF-8, oldest message first. Where it does not fit, the oldest
 * messages are left out and `isTrimmed` is true.
 */
export async function readConversation(
  history: History,
  chatId: string,
  maxBytes: number,
): Promise<Result<{ readonly text: string; readonly isTrimmed: boolean }, string>> {
  let text = ''
  let isTrimmed = false
  const read = await visitMessages(history, chatId, (message) => {
    if (!message.text) return true
    const entry = `${SPEAKERS[message.role]}:\n${message.text}`
    const joined = text ? entry + SEPARATOR + text : entry
    isTrimmed = getByteLength(joined) > maxBytes
    if (!isTrimmed) text = joined
    else if (!text) text = cutText(entry, maxBytes)
    return !isTrimmed
  })
  return read.ok ? asValue({ text, isTrimmed }) : read
}
