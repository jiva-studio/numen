/** The saved chats of the phone of a story: how long they are kept, and those of the open vault. Everything is invented. */
import { Code, ConnectError } from '@connectrpc/connect'
import { createPluginDataRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { PluginRefusal } from '@/shared/testing/pluginFetch'
import { PHONE_VAULT_ID } from '@/shared/testing/syncWire'

const DATE = '2026-12-21T09:40:00Z'

export const CHAT_HISTORY_SERVICE = 'test.chat-history.service'

const createSummary = (index: number) => ({
  chatId: `00000000-0000-4000-8000-${String(index).padStart(12, '0')}`,
  title: `Conversation ${index}`,
  sourceRevision: 1,
  createdAt: DATE,
  lastMessageAt: DATE,
  lastModifiedAt: DATE,
})

/** The answers of the history service, 12 chats of the open vault, and the client that deletes them. */
export function createStoryChats(isDeleteFailing: boolean) {
  let policy: unknown = { unit: 'forever', count: 0 }
  let proposed: unknown
  let chats = Array.from({ length: 12 }, (_, index) => createSummary(index + 1))
  const answers = {
    GetRetention: () => policy,
    PreviewRetention: (request: unknown) => {
      proposed = request
      return {
        token: 'preview',
        affectedCount: (request as { unit: string }).unit === 'forever' ? 0 : 3,
      }
    },
    ConfirmRetention: () => {
      if (!proposed) return new PluginRefusal('failed_precondition', 'chat changed')
      policy = proposed
      proposed = undefined
      return policy
    },
    ListChats: () => ({ chats, revision: 1, nextCursor: '' }),
  }
  const data = createPluginDataRpc(
    createCoreTransport({
      pluginData: {
        deletePluginData: (request, context) => {
          if (isDeleteFailing) throw new ConnectError('the core stopped', Code.Unknown)
          if (
            request.pluginId !== CHAT_HISTORY_SERVICE ||
            context.requestHeader.get('Numen-Vault') !== PHONE_VAULT_ID
          )
            throw new ConnectError('the vault changed', Code.FailedPrecondition)
          chats = []
          return {}
        },
      },
    }),
  )
  return { answers, data }
}
