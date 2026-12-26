import { asFailure, asValue, type Result } from '@numen/result'
import type * as chathistory from './types'
import {
  readAcknowledgement,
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

export interface CallOptions {
  /** The request is sent so that it completes after the window goes away. */
  readonly isKeptAlive?: boolean
}

export interface Transport {
  call(
    method: string,
    request: object,
    options?: CallOptions,
  ): Promise<Result<unknown, chathistory.HistoryError>>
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
type OutputRequest = VaultRequest &
  Omit<chathistory.TurnEnd, 'status' | 'error'> & { status: string; error: string }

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
  finishTurn(output: chathistory.TurnEnd): Promise<Result<undefined, chathistory.HistoryError>>
}

export interface ChatHistoryApi {
  listChats(
    query: chathistory.ChatQuery,
  ): Promise<Result<chathistory.ChatPage, chathistory.HistoryError>>
  getMessages(
    query: chathistory.MessageQuery,
  ): Promise<Result<chathistory.MessagePage, chathistory.HistoryError>>
  readonly turns: TurnWriter
  renameChat(chatId: string, title: string): Promise<Result<undefined, chathistory.HistoryError>>
  deleteChat(chatId: string): Promise<Result<undefined, chathistory.HistoryError>>
  /** A failed subscription emits one error and ends. Aborting ends the stream silently. */
  watchChanges(
    revision: number,
    signal: AbortSignal,
  ): AsyncGenerator<Result<number, chathistory.HistoryError>, void>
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
    getMessages: (query) => {
      const request = { limit: PAGE_SIZE, ...query, vaultId }
      return api.call<MessageRequest, chathistory.MessagePage>('GetMessages', request, (value) =>
        readMessagePage(value, request.chatId),
      )
    },
    turns: createTurnWriter(api, createUnfinishedRuns(transport, vaultId), vaultId),
    renameChat: (chatId, title) =>
      acknowledge(
        api.call<ChatRequest & { title: string }, Empty>(
          'RenameChat',
          { vaultId, chatId, title },
          readAcknowledgement,
        ),
      ),
    deleteChat: (chatId) =>
      acknowledge(
        api.call<ChatRequest, Empty>('DeleteChat', { vaultId, chatId }, readAcknowledgement),
      ),
    async *watchChanges(revision, signal) {
      const isStopped = () => signal.aborted
      if (isStopped()) return
      const stream = api.stream<VaultRequest & { revision: number }, { revision: number }>(
        'WatchChanges',
        { vaultId, revision },
        signal,
        readRevision,
      )
      try {
        for (;;) {
          const next = await stream.next()
          if (isStopped()) return
          if (next.done === true && next.value) yield asFailure(next.value)
          if (next.done === true) return
          yield asValue(next.value.revision)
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

/**
 * The runs the window has started and not saved. A window that is closed or reloaded saves no answer, so it marks
 * them interrupted as it goes.
 */
function createUnfinishedRuns(transport: Transport, vaultId: string) {
  const runs = new Map<string, string>()

  function interrupt() {
    for (const [runId, chatId] of runs) {
      const request = {
        vaultId,
        chatId,
        runId,
        sequence: 1,
        status: 'interrupted',
        text: '',
        error: '',
      }
      // The page is gone before an answer, and a failure has no one to reach.
      transport.call('FinishTurn', request, { isKeptAlive: true }).catch(() => undefined)
      remove(runId)
    }
  }

  function add(runId: string, chatId: string) {
    if (typeof window === 'undefined') return
    runs.set(runId, chatId)
    window.addEventListener('pagehide', interrupt)
  }

  function remove(runId: string) {
    if (runs.delete(runId) && runs.size === 0) window.removeEventListener('pagehide', interrupt)
  }

  return { add, remove }
}

function createTurnWriter(
  api: ContractApi,
  unfinished: ReturnType<typeof createUnfinishedRuns>,
  vaultId: string,
): TurnWriter {
  return {
    beginTurn: async (start) => {
      const request = { ...start, vaultId }
      const receipt = await api.call<VaultRequest & chathistory.TurnStart, chathistory.TurnReceipt>(
        'BeginTurn',
        request,
        (value) => readReceipt(value, request),
      )
      if (receipt.ok && receipt.value.isStarted) unfinished.add(start.runId, start.chatId)
      return receipt
    },
    finishTurn: async (output) => {
      const saved = await acknowledge(
        api.call<OutputRequest, Empty>(
          'FinishTurn',
          { error: '', ...output, vaultId },
          readAcknowledgement,
        ),
      )
      if (saved.ok) unfinished.remove(output.runId)
      return saved
    },
  }
}
