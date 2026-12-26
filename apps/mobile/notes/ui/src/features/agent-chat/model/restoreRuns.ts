import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { Ref } from 'vue'
import type { Chat, ChatTurn, Reply, ReplyUndo } from '../lib/chat'

/** What the runs changed, by run. */
export type RunReplies = ReadonlyMap<
  string,
  Pick<Reply, 'changes' | 'run'> & { readonly undo?: ReplyUndo }
>

/** Whether the two hold the same messages with the same text, whatever was read about them since. */
export function isSameTranscript(a?: readonly ChatTurn[], b?: readonly ChatTurn[]): boolean {
  return (
    a?.length === b?.length &&
    (a ?? []).every(
      (turn, at) => turn.messageId === b?.[at]?.messageId && turn.text === b?.[at]?.text,
    )
  )
}

/** Gives the replies of the messages what their runs changed, which the saved messages do not hold. */
export async function restoreRuns(
  chats: Ref<readonly Chat[]>,
  page: chathistory.MessagePage,
  read: (runs: readonly string[], since: number) => Promise<RunReplies>,
): Promise<void> {
  const { chatId } = page.chat
  const turns = chats.value.find((chat) => chat.id === chatId)?.turns ?? []
  const known = new Set(turns.filter((turn) => turn.run).map((turn) => turn.messageId))
  const runs = new Map(
    page.messages
      .filter((message) => message.role === 'assistant' && !known.has(message.messageId))
      .map((message) => [message.messageId, message.runId]),
  )
  if (!runs.size) return
  const times = page.messages.flatMap(({ at }) => (at ? [Date.parse(at)] : []))
  const since = Math.min(...times)
  const replies = await read([...runs.values()], since)
  const restore = (turn: ChatTurn): ChatTurn => {
    const reply = replies.get(runs.get(turn.messageId ?? '') ?? '')
    return reply ? { ...turn, ...reply } : turn
  }
  chats.value = chats.value.map((chat) =>
    chat.id === chatId ? { ...chat, turns: chat.turns.map(restore) } : chat,
  )
}
