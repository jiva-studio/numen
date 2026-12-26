import { asValue } from '@numen/result'
import { createChatHistoryApi } from '@/features/agent-chat'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch } from '@/shared/testing/pluginFetch'
import { agent } from './chats'

const chatId = '11111111-1111-4111-8111-111111111111'
const questionId = '22222222-2222-4222-8222-222222222222'
const answerId = '33333333-3333-4333-8333-333333333333'
const runId = '44444444-4444-4444-8444-444444444444'
const at = '2026-12-18T10:30:00Z'
const title = 'Atlas field guide'
const summary = {
  chatId,
  title,
  sourceRevision: 2,
  createdAt: at,
  lastMessageAt: at,
  lastModifiedAt: at,
}

const question = 'What should the offline guide cover?'
const answer =
  'Start with the offline badge. The map stays available without a connection, and edits sync when the phone reconnects.'
const messages = [
  {
    messageId: questionId,
    runId,
    parentId: '',
    role: 'user',
    text: question,
    status: 'completed',
    sequence: 0,
    isInterrupted: false,
    at,
    agent: '',
    model: '',
    error: '',
  },
  {
    messageId: answerId,
    runId,
    parentId: questionId,
    role: 'assistant',
    text: answer,
    status: 'completed',
    sequence: 1,
    isInterrupted: false,
    at,
    agent: 'Numen',
    model: 'local',
    error: '',
  },
]

const hits = [
  { chatId, messageId: answerId, title, excerpt: answer },
  { chatId, messageId: questionId, title, excerpt: question },
]

export function createHistoryAgent() {
  const plugin = createPluginFetch({
    ListChats: { chats: [summary], revision: 2, nextCursor: '' },
    GetMessages: { chat: summary, messages, hasEarlier: false, hasLater: false, revision: 2 },
  })
  const caller = createPluginCaller('http://127.0.0.1:41234', 'token', plugin.fetch)
  return {
    ask: agent.ask,
    undo: agent.undo,
    listModels: agent.listModels,
    readRunReplies: agent.readRunReplies,
    searchHistory: (query: string) =>
      Promise.resolve(
        asValue(
          getHistoryResults(query).map((hit) => ({
            chatId: hit.target.groupId,
            messageId: hit.target.sourceId,
            title: hit.title,
            excerpt: hit.text,
            ranges: hit.matchRanges,
          })),
        ),
      ),
    createChatHistory: () =>
      createChatHistoryApi(caller, 'test.chat-history.service', () => 'notebook'),
  }
}

export function getHistoryResults(query: string) {
  return hits
    .filter((hit) => hit.excerpt.toLowerCase().includes(query.toLowerCase()))
    .map((hit) => ({
      kind: 'chat',
      title: hit.title,
      text: hit.excerpt,
      matchRanges: [
        {
          start: hit.excerpt.toLowerCase().indexOf(query.toLowerCase()),
          end: hit.excerpt.toLowerCase().indexOf(query.toLowerCase()) + query.length,
        },
      ],
      target: {
        pluginId: 'test.chat-history.service',
        collection: 'chats',
        groupId: hit.chatId,
        sourceId: hit.messageId,
        at,
      },
    }))
}
