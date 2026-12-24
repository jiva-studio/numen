import type { chathistory } from '@numen/plugin-sdk/contracts'

export { createAgentApi } from './api/agent'
export { createChatHistoryApi } from './api/history'
export type ChatHistoryApi = chathistory.ChatHistoryApi
export type ChatSummary = chathistory.ChatSummary
export { getChatRows, type ChatListRow, type ChatSearch, type ChatSort } from './lib/chatList'
export type ChatArchive = NonNullable<ReturnType<typeof import('./model/useChats').useChats>['archive']>
export { getActionButtons } from './lib/actionButtons'
export type { Agent, AgentScreenContext, Chat, ReplyAction } from './lib/chat'
export {
  getReplyLinkPieces,
  isExternalReplyLink,
  readReplyDestination,
  readReplyLinkPath,
  type ChatTarget,
} from './lib/replyLinks'
export { createAgentModel } from './model/createAgentModel'
export { useChatSubscription } from './model/useChatSubscription'
export { useChats } from './model/useChats'
export { default as ChatPage } from './ui/ChatPage/ChatPage.vue'
export { default as ChatsView } from './ui/ChatsView/ChatsView.vue'
export { WORDS as CHAT_WORDS } from './words'
