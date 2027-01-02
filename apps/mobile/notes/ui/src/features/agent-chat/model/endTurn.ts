/** How a turn ends: what it puts into the chat and the card once the agent answered, or once it could not be asked. */
import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { addTurn, type Chat, type ChatTurn, type Reply } from '../lib/chat'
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
  readonly writer: { readonly answerId: string; getText(): string }
}

export function createTurnEnd(
  options: Pick<ChatsOptions, 'now' | 'onRejected'>,
  chats: Ref<readonly Chat[]>,
  archive: ReturnType<typeof useChatArchive>,
  context: { answer: AnswerDisplay; tasks: ReturnType<typeof createAnswerTasks> },
) {
  const { answer, tasks } = context

  const saveTurn = (chatId: string, text: string, turn: ChatTurn): void => {
    const chat = chats.value.find((entry) => entry.id === chatId)
    archive.append(addTurn(chat, options.now, { chatId, text, turn }))
  }

  /** Whether the chat takes a new turn on the screen: only while its latest messages are shown. */
  const isAtEnd = (chatId: string): boolean => {
    const page = archive.opened.value
    return page?.chatId === chatId && !page.hasLater
  }

  async function finish({ chatId, text, run, answered, saved, writer }: Ending): Promise<void> {
    const shown = getDisplayedReply(answered, writer.getText())
    const reply = shown.ok ? shown.value : { text: shown.error, failure: shown.error }
    const result = withSaveError(reply, saved)
    if (isAtEnd(chatId)) {
      saveTurn(chatId, text, getReplyTurn(result, writer.answerId, saved, getAgentWords(answered, writer.getText())))
    }
    answer.settle(chatId, run, result)
    tasks.release(chatId, run)
    if (saved?.ok) await archive.catalogue.load()
  }

  /** A message that was not sent goes back to the person. */
  function reject(chatId: string, text: string, run: number, message: string): void {
    answer.drop(run)
    options.onRejected(text, message)
    tasks.release(chatId, run)
  }

  return { saveTurn, finish, reject }
}

/** Returns what the agent wrote: the whole answer, or the part that came before it failed. */
function getAgentWords(answered: Result<Reply, string>, partial: string): string {
  return answered.ok && !answered.value.failure ? answered.value.text : partial
}
