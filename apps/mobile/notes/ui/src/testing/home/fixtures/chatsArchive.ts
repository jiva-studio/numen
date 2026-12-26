/** Chats of a story or a test in the history of the phone kept in memory. */
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asValue } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Chat } from '@/features/agent-chat'

/**
 * The history with these chats in it, each a question and its reply in turns, under their titles. It keeps the text of
 * each turn; what a run changed is read by the agent, as the app reads it from the history of the core.
 */
export function createChatsArchive(chats: readonly Chat[]): chathistorytest.MemoryArchive {
  const archive = chathistorytest.createMemoryArchive()
  // The memory archive takes a turn as it is called, so every chat is there once this returns.
  runInBackground(Promise.all(chats.flatMap((chat) => seedChat(archive, chat))), reportFailure)
  const getTitle = <T extends { readonly chatId: string; readonly title: string }>(summary: T) => ({
    ...summary,
    title: chats.find((chat) => chat.id === summary.chatId)?.title ?? summary.title,
  })
  return {
    ...archive,
    listChats: async (query) => {
      const listed = await archive.listChats(query)
      return listed.ok
        ? asValue({ ...listed.value, chats: listed.value.chats.map(getTitle) })
        : listed
    },
    getMessages: async (query) => {
      const page = await archive.getMessages(query)
      return page.ok ? asValue({ ...page.value, chat: getTitle(page.value.chat) }) : page
    },
  }
}

function seedChat(archive: chathistorytest.MemoryArchive, chat: Chat): Promise<unknown>[] {
  let parentId = ''
  return chat.turns.flatMap((reply, at) => {
    const question = chat.turns.at(at - 1)
    if (reply.isMine || !question?.isMine) return []
    const answerId = `${chat.id}-${at}`
    const runId = reply.run ?? answerId
    const begun = archive.turns.beginTurn({
      chatId: chat.id,
      runId,
      questionId: `${chat.id}-${at - 1}`,
      answerId,
      parentId,
      text: question.text,
      agent: 'numen-agent',
      model: 'example/heron',
    })
    const finished = archive.turns.finishTurn({
      chatId: chat.id,
      runId,
      sequence: 1,
      text: reply.text,
      status: 'completed',
    })
    parentId = answerId
    return [begun, finished]
  })
}
