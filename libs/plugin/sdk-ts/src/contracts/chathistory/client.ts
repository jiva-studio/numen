import { asFailure, asValue, type Result } from '@numen/result'
import type * as chathistory from './types'
import {
  readAcknowledgement,
  readChatHits,
  readChatPage,
  readMessagePage,
  readReceipt,
  readRevision,
} from './read'

const PAGE_SIZE = 20
const vaultChanged: chathistory.HistoryError = {
  code: 'vault_changed',
  message: 'The open vault changed. Open the chat list again.',
}

export interface Transport {
  call(method: string, request: object): Promise<Result<unknown, chathistory.HistoryError>>
  stream(
    method: string,
    request: object,
    signal: AbortSignal,
  ): AsyncGenerator<unknown, chathistory.HistoryError | null>
}

type Reply<T> = Result<T, chathistory.HistoryError>
type Empty = Record<string, never>
type VaultRequest = { vaultId: string }
type ChatRequest = VaultRequest & { chatId: string }
type ListRequest = VaultRequest & { sort: string; order: string; limit: number; cursor: string }
type MessageRequest = ChatRequest & {
  messageId?: string
  beforeId?: string
  afterId?: string
  limit: number
}
type OutputRequest = VaultRequest & chathistory.TurnOutput & { status: string; error: string }

interface ContractApi {
  call<Req extends object, Res>(
    method: string,
    request: Req,
    read: (value: unknown) => Reply<Res>,
  ): Promise<Reply<Res>>
  stream<Req extends object, Res>(
    method: string,
    request: Req,
    signal: AbortSignal,
    read: (value: unknown) => Reply<Res>,
  ): AsyncGenerator<Res, chathistory.HistoryError | null>
}

function createContractApi(transport: Transport, isCurrent: () => boolean): ContractApi {
  return {
    async call(method, request, read) {
      if (!isCurrent()) return asFailure(vaultChanged)
      const answer = await transport.call(method, request)
      if (!isCurrent()) return asFailure(vaultChanged)
      return answer.ok ? read(answer.value) : answer
    },
    async *stream(method, request, signal, read) {
      if (!isCurrent()) return vaultChanged
      const stream = transport.stream(method, request, signal)
      try {
        for (;;) {
          const next = await stream.next()
          if (next.done === true) return next.value
          if (!isCurrent()) return vaultChanged
          const change = read(next.value)
          if (!change.ok) return change.error
          yield change.value
        }
      } finally {
        await stream.return(null)
      }
    },
  }
}

export interface TurnWriter {
  beginTurn(
    start: chathistory.TurnStart,
  ): Promise<Result<chathistory.TurnReceipt, chathistory.HistoryError>>
  appendOutput(output: chathistory.TurnOutput): Promise<Result<undefined, chathistory.HistoryError>>
  finishTurn(output: chathistory.TurnEnd): Promise<Result<undefined, chathistory.HistoryError>>
}

export interface ChatHistoryApi {
  listChats(
    query: chathistory.ChatQuery,
  ): Promise<Result<chathistory.ChatPage, chathistory.HistoryError>>
  searchChats(query: chathistory.ChatSearch): Promise<Reply<readonly chathistory.ChatHit[]>>
  getMessages(
    query: chathistory.MessageQuery,
  ): Promise<Result<chathistory.MessagePage, chathistory.HistoryError>>
  readonly turns: TurnWriter
  renameChat(chatId: string, title: string): Promise<Result<undefined, chathistory.HistoryError>>
  deleteChat(chatId: string): Promise<Result<undefined, chathistory.HistoryError>>
  watchChanges(
    revision: number,
    signal: AbortSignal,
  ): AsyncGenerator<number, chathistory.HistoryError | null>
}

/** The caller belongs to one opening of a vault. Each request keeps that vault's identity. */
export function createClient(getVaultId: () => string, transport: Transport): ChatHistoryApi {
  const vaultId = getVaultId()
  const isCurrent = (): boolean => vaultId !== '' && vaultId === getVaultId()

  const api = createContractApi(transport, isCurrent)

  return {
    listChats: (query) =>
      api.call<ListRequest, chathistory.ChatPage>(
        'ListChats',
        { limit: PAGE_SIZE, cursor: '', ...query, vaultId },
        readChatPage,
      ),
    async searchChats(query) {
      const { chatId } = query
      const answer = await api.call<
        VaultRequest & chathistory.ChatSearch,
        { hits: readonly chathistory.ChatHit[] }
      >('SearchChats', { ...query, vaultId }, (value) => readChatHits(value, chatId))
      return answer.ok ? asValue(answer.value.hits) : answer
    },
    getMessages: (query) =>
      api.call<MessageRequest, chathistory.MessagePage>(
        'GetMessages',
        { limit: PAGE_SIZE, ...query, vaultId },
        (value) => readMessagePage(value, query.chatId),
      ),
    turns: createTurnWriter(api, vaultId),
    renameChat: (chatId, title) =>
      acknowledge(
        api.call<ChatRequest & { title: string }, Empty>(
          'RenameChat',
          { vaultId, chatId, title },
          readAcknowledgement,
        ),
      ),
    deleteChat: (chatId) =>
      acknowledge(api.call<ChatRequest, Empty>('DeleteChat', { vaultId, chatId }, readAcknowledgement)),
    async *watchChanges(revision, signal) {
      const stream = api.stream<VaultRequest & { revision: number }, { revision: number }>(
        'WatchChanges',
        { vaultId, revision },
        signal,
        readRevision,
      )
      try {
        for (;;) {
          const next = await stream.next()
          if (next.done === true) return next.value
          yield next.value.revision
        }
      } finally {
        await stream.return(null)
      }
    },
  }
}

async function acknowledge(answer: Promise<Reply<Empty>>): Promise<Reply<undefined>> {
  const result = await answer
  return result.ok ? asValue(undefined) : result
}

function createTurnWriter(
  api: ContractApi,
  vaultId: string,
): TurnWriter {
  return {
    beginTurn: (start) =>
      api.call<VaultRequest & chathistory.TurnStart, chathistory.TurnReceipt>(
        'BeginTurn',
        { ...start, vaultId },
        (value) => readReceipt(value, start),
      ),
    appendOutput: (output) =>
      acknowledge(
        api.call<OutputRequest, Empty>(
          'AppendOutput',
          { ...output, vaultId, status: 'pending', error: '' },
          readAcknowledgement,
        ),
      ),
    finishTurn: (output) =>
      acknowledge(
        api.call<OutputRequest, Empty>('FinishTurn', { error: '', ...output, vaultId }, readAcknowledgement),
      ),
  }
}
