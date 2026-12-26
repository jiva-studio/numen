/** How a turn ends: what it puts into the chat and the card once the agent answered, or once it could not be asked. */
import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { updateChat, type Chat, type ChatTurn, type Reply } from '../lib/chat'
import { getDisplayedReply, getReplyTurn, withSaveError } from './replyTurn'
import type { createAnswerTasks } from './createAnswerTasks'
import type { AnswerDisplay, ChatsOptions } from './sendTurn'
import type { useChatArchive } from './useChatArchive'

/** The answer of one run, and the ids and the text kept of it when it is saved in the history. */
interface Ending {
  readonly chatId: string
  readonly text: string
  readonly run: number
  readonly answered: Result<Reply, string>
  readonly saved: Result<undefined, chathistory.HistoryError> | undefined
  readonly writer: { readonly answerId: string; getText(): string } | undefined
}

export function createTurnEnd(
  options: Pick<ChatsOptions, 'now' | 'onRejected'>,
  chats: Ref<readonly Chat[]>,
  archive: ReturnType<typeof useChatArchive> | undefined,
  context: { answer: AnswerDisplay; tasks: ReturnType<typeof createAnswerTasks> },
) {
  const { answer, tasks } = context

  const saveTurn = (chatId: string, text: string, turn: ChatTurn): void => {
    const updated = updateChat(chats.value, options.now, { chatId, text, turn })
    if (!archive) {
      chats.value = updated
      return
    }
    const chat = updated.find((entry) => entry.id === chatId)
    if (chat) archive.append(chat)
  }

  /** Whether the chat takes a new turn on the screen: a saved one only while its latest messages are shown. */
  const isAtEnd = (chatId: string): boolean => {
    const page = archive?.opened.value
    return !archive || (page?.chatId === chatId && !page.hasLater)
  }

  async function finish({ chatId, text, run, answered, saved, writer }: Ending): Promise<void> {
    const shown = getDisplayedReply(answered, writer?.getText())
    const reply = shown.ok ? shown.value : { text: shown.error, failure: shown.error }
    const result = withSaveError(reply, saved)
    if (isAtEnd(chatId)) {
      saveTurn(chatId, text, getReplyTurn(result, writer?.answerId, saved))
    }
    answer.settle(chatId, run, result)
    tasks.release(chatId, run)
    if (archive && saved?.ok) await archive.catalogue.load()
  }

  /** A message of a saved chat goes back to the person; without a history the chat keeps it with the reason. */
  function reject(chatId: string, text: string, run: number, message: string): void {
    if (archive) {
      answer.drop(run)
      options.onRejected(text, message)
    } else {
      saveTurn(chatId, text, { text: message, failure: message, isMine: false })
      answer.settle(chatId, run, { text: message })
    }
    tasks.release(chatId, run)
  }

  return { saveTurn, finish, reject }
}
