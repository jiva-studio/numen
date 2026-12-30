import type { chathistory } from '@numen/plugin-sdk/contracts'
import type { useChatArchive } from './model/useChatArchive'

export { createAgentApi } from './api/agent'
export { createChatHistoryApi } from './api/history'
export { createChatSettingsApi, type ChatSettingsApi, type VaultChats } from './api/chatSettings'
export type ChatHistoryApi = chathistory.ChatHistoryApi
export { getChatRows, getChatMatches, type ChatListRow } from './lib/chatList'
export type ChatArchive = ReturnType<typeof useChatArchive>
export { getActionButtons } from './lib/actionButtons'
export type { Agent, AgentScreenContext, Chat, ReplyAction } from './lib/chat'
export {
  getReplyLinkPieces,
  getUnresolvedReplyLinks,
  isExternalReplyLink,
  readReplyDestination,
  type ChatTarget,
} from './lib/replyLinks'
export { createAgentModel } from './model/createAgentModel'
export { useChatSubscription } from './model/useChatSubscription'
export { useChats } from './model/useChats'
export { useNotePaths } from './model/useNotePaths'
export { useRetentionRefresh } from './model/useRetentionRefresh'
export { default as ChatActions } from './ui/ChatsView/ChatActions.vue'
export { default as ChatPage } from './ui/ChatPage/ChatPage.vue'
export { default as ChatsView } from './ui/ChatsView/ChatsView.vue'
