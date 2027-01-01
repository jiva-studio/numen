import { asValue, type Result } from '@numen/result'
import { createEarlierTurn, type EarlierMessage } from '../acp'
import type { ChatHistoryApi } from './client'
import type { HistoryError, SavedMessage } from './types'

/** The most messages one read of the archive returns. */
const MESSAGE_LIMIT = 100

/** A turn the archive holds: its place in the chat, and the text of the answer where it was completed. */
interface FinishedTurn {
  readonly chatId: string
  readonly answerId: string
  readonly question: string
  readonly answer?: string
}

/**
 * What was said in a chat, for the agent that answers its next question. read lists the messages up to the answer
 * parentId, which is empty for a chat that starts. The archive is read for the first question of a chat and after
 * another window or device continued it; otherwise the messages come from memory.
 */
export interface ChatContext {
  read(chatId: string, parentId: string): Promise<Result<readonly EarlierMessage[], HistoryError>>
  append(earlier: readonly EarlierMessage[], turn: FinishedTurn): void
}

/** Creates the context of the chat a question was last asked in. */
export function createChatContext(history: Pick<ChatHistoryApi, 'getMessages'>): ChatContext {
  let known = { chatId: '', answerId: '', messages: [] as readonly EarlierMessage[] }
  return {
    async read(chatId, parentId) {
      if (!parentId) return asValue([])
      if (known.chatId === chatId && known.answerId === parentId) return asValue(known.messages)
      const page = await history.getMessages({ chatId, limit: MESSAGE_LIMIT })
      if (!page.ok) return page
      const end = page.value.messages.findIndex(
        (message) => message.role === 'assistant' && message.messageId === parentId,
      )
      const messages = listEarlierMessages(page.value.messages.slice(0, end + 1))
      known = { chatId, answerId: parentId, messages }
      return asValue(messages)
    },
    append(earlier, { chatId, answerId, question, answer }) {
      known = { chatId, answerId, messages: [...earlier, ...createEarlierTurn(question, answer)] }
    },
  }
}

function listEarlierMessages(messages: readonly SavedMessage[]): readonly EarlierMessage[] {
  const completed = new Map(
    messages
      .filter((message) => message.role === 'assistant' && message.status === 'completed')
      .map((message) => [message.parentId, message.text]),
  )
  return messages
    .filter((message) => message.role === 'user')
    .flatMap((message) => createEarlierTurn(message.text, completed.get(message.messageId)))
}
