/** Chats of a story or a test in the history of the phone kept in memory. */
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asValue } from '@numen/result'
import { getNow, reportFailure, runInBackground } from '@numen/ui'
import type { Chat } from '@/features/agent-chat'

const FIRST_TIME = Date.parse('2026-01-01T00:00:00Z')

/**
 * The history with these chats in it, each a question and its reply in turns, under their titles. It keeps the text of
 * each turn; what a run changed is read by the agent, as the app reads it from the history of the core. `days` gives a
 * chat its day of January in this year by its id; the other chats have the time of the archive.
 */
export function createChatsArchive(
  chats: readonly Chat[],
  days: Readonly<Partial<Record<string, number>>> = {},
): chathistorytest.MemoryArchive {
  const year = new Date(getNow()).getFullYear()
  let time: number | undefined = FIRST_TIME
  const archive = chathistorytest.createMemoryArchive(() => time ?? getNow())
  // The memory archive takes a turn and its time as it is called, so every chat is there once this returns.
  const seeded = chats.flatMap((chat) => {
    const day = days[chat.id]
    time = day === undefined ? FIRST_TIME : new Date(year, 0, day, 12).getTime()
    return seedChat(archive, chat)
  })
  time = undefined
  runInBackground(Promise.all(seeded), reportFailure)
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
