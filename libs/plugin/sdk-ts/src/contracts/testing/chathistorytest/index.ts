/** Chat History as the tests of a plugin serve it: the chats are kept in memory under the rules of the archive. */
import { asFailure, asValue } from '@numen/result'
import type {
  ChatHistoryApi,
  MessagePage,
  MessageQuery,
  SavedMessage,
  TurnEnd,
  TurnStart,
} from '../../chathistory'

const PAGE_SIZE = 20
const AT = '2026-01-01T00:00:00Z'
const MISSING = asFailure({ code: 'not_found', message: 'the chat does not exist' })
const CONFLICT = asFailure({ code: 'failed_precondition', message: 'the chat has changed' })

/** An archive in memory. reads holds every query for messages, and chats the messages of each chat. */
export interface MemoryArchive extends ChatHistoryApi {
  readonly reads: MessageQuery[]
  readonly chats: ReadonlyMap<string, readonly SavedMessage[]>
}

/** Creates an empty archive that a test fills through its turns. */
export function createMemoryArchive(): MemoryArchive {
  const chats = new Map<string, SavedMessage[]>()
  const reads: MessageQuery[] = []
  const waiting = new Set<() => void>()
  let revision = 0

  const publishChange = () => {
    revision += 1
    for (const resolve of waiting) resolve()
    waiting.clear()
  }

  const waitForChange = (signal: AbortSignal) =>
    new Promise<void>((resolve) => {
      waiting.add(resolve)
      signal.addEventListener('abort', () => resolve(), { once: true })
    })

  const createSummary = (chatId: string) => ({
    chatId,
    title: chats.get(chatId)?.[0]?.text ?? '',
    sourceRevision: chats.get(chatId)?.length ?? 0,
    createdAt: AT,
    lastMessageAt: AT,
    lastModifiedAt: AT,
  })

  return {
    reads,
    chats,
    listChats: () =>
      Promise.resolve(
        asValue({ chats: [...chats.keys()].map(createSummary), revision, nextCursor: '' }),
      ),
    getMessages: (query) => {
      reads.push(query)
      const messages = chats.get(query.chatId)
      if (!messages) return Promise.resolve(MISSING)
      return Promise.resolve(
        asValue({ chat: createSummary(query.chatId), revision, ...readPage(messages, query) }),
      )
    },
    turns: {
      beginTurn: (start) => {
        const messages = chats.get(start.chatId) ?? []
        const previous = messages.at(-1)
        if (previous?.status === 'pending' || (previous?.messageId ?? '') !== start.parentId) {
          return Promise.resolve(CONFLICT)
        }
        chats.set(start.chatId, [...messages, ...createTurn(start)])
        publishChange()
        const { chatId, runId, answerId } = start
        return Promise.resolve(asValue({ chatId, runId, answerId, revision, isStarted: true }))
      },
      finishTurn: (end) => {
        const messages = chats.get(end.chatId)
        if (!messages) return Promise.resolve(MISSING)
        chats.set(end.chatId, finishAnswer(messages, end))
        publishChange()
        return Promise.resolve(asValue(undefined))
      },
    },
    renameChat: () => Promise.resolve(asValue(undefined)),
    deleteChat: (chatId) => {
      chats.delete(chatId)
      publishChange()
      return Promise.resolve(asValue(undefined))
    },
    async *watchChanges(known, signal) {
      let seen = known
      while (!signal.aborted) {
        if (seen !== revision) {
          seen = revision
          yield asValue(seen)
        } else await waitForChange(signal)
      }
    },
  }
}

function createTurn(start: TurnStart): readonly SavedMessage[] {
  const { runId, questionId, answerId, parentId, text, agent, model } = start
  const shared = { runId, isInterrupted: false, at: AT, error: '' }
  return [
    {
      ...shared,
      messageId: questionId,
      parentId,
      sequence: 0,
      role: 'user',
      text,
      status: 'completed',
      agent: '',
      model: '',
    },
    {
      ...shared,
      messageId: answerId,
      parentId: questionId,
      sequence: 0,
      role: 'assistant',
      text: '',
      status: 'pending',
      agent,
      model,
    },
  ]
}

function finishAnswer(messages: readonly SavedMessage[], end: TurnEnd): SavedMessage[] {
  const { runId, sequence, text, status, error = '' } = end
  return messages.map((message) =>
    message.runId === runId && message.role === 'assistant'
      ? { ...message, sequence, text, status, error }
      : message,
  )
}

function readPage(
  messages: readonly SavedMessage[],
  query: MessageQuery,
): Pick<MessagePage, 'messages' | 'hasEarlier' | 'hasLater'> {
  const limit = query.limit ?? PAGE_SIZE
  const getIndex = (id: string) => messages.findIndex((message) => message.messageId === id)
  let end = messages.length
  if (query.beforeId) end = getIndex(query.beforeId)
  if (query.afterId) end = Math.min(getIndex(query.afterId) + 1 + limit, messages.length)
  if (query.messageId) end = Math.min(getIndex(query.messageId) + 1, messages.length)
  const start = Math.max(end - limit, 0)
  return {
    messages: messages.slice(start, end),
    hasEarlier: start > 0,
    hasLater: end < messages.length,
  }
}
