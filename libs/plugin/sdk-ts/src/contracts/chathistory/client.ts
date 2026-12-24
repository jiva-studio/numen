import { asFailure, type Result } from '@numen/result'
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

export interface Transport {
  call(method: string, request: object): Promise<Result<unknown, chathistory.HistoryError>>
  stream(
    method: string,
    request: object,
    signal: AbortSignal,
  ): AsyncGenerator<unknown, chathistory.HistoryError | null>
}

export interface ChatHistoryApi {
  listChats(
    query: chathistory.ChatQuery,
  ): Promise<Result<chathistory.ChatPage, chathistory.HistoryError>>
  getMessages(
    query: chathistory.MessageQuery,
  ): Promise<Result<chathistory.MessagePage, chathistory.HistoryError>>
  beginTurn(
    start: chathistory.TurnStart,
  ): Promise<Result<chathistory.TurnReceipt, chathistory.HistoryError>>
  appendOutput(output: chathistory.TurnOutput): Promise<Result<undefined, chathistory.HistoryError>>
  finishTurn(output: chathistory.TurnEnd): Promise<Result<undefined, chathistory.HistoryError>>
  renameChat(chatId: string, title: string): Promise<Result<undefined, chathistory.HistoryError>>
  deleteChat(chatId: string): Promise<Result<undefined, chathistory.HistoryError>>
  watchChanges(
    revision: number,
    signal: AbortSignal,
  ): AsyncGenerator<number, chathistory.HistoryError | null>
}

/** The caller belongs to one opening of a vault. Each request keeps that vault's identity. */
export function createClient(getVaultId: () => string, api: Transport): ChatHistoryApi {
  const vaultId = getVaultId()
  const isCurrent = (): boolean => vaultId !== '' && vaultId === getVaultId()

  async function call<T>(
    method: string,
    request: object,
    read: (value: unknown) => Result<T, chathistory.HistoryError>,
  ): Promise<Result<T, chathistory.HistoryError>> {
    if (!isCurrent()) return asFailure(vaultChanged)
    const answer = await api.call(method, { ...request, vaultId })
    if (!isCurrent()) return asFailure(vaultChanged)
    return answer.ok ? read(answer.value) : answer
  }

  return {
    listChats: (query) =>
      call('ListChats', { limit: PAGE_SIZE, cursor: '', ...query }, readChatPage),
    getMessages: (query) =>
      call('GetMessages', { limit: PAGE_SIZE, ...query }, (value) =>
        readMessagePage(value, query.chatId),
      ),
    beginTurn: (start) => call('BeginTurn', start, (value) => readReceipt(value, start)),
    appendOutput: (output) =>
      call('AppendOutput', { ...output, status: 'pending', error: '' }, readAcknowledgement),
    finishTurn: (output) => call('FinishTurn', { error: '', ...output }, readAcknowledgement),
    renameChat: (chatId, title) => call('RenameChat', { chatId, title }, readAcknowledgement),
    deleteChat: (chatId) => call('DeleteChat', { chatId }, readAcknowledgement),
    async *watchChanges(revision, signal) {
      if (!isCurrent()) return vaultChanged
      const stream = api.stream('WatchChanges', { vaultId, revision }, signal)
      try {
        for (;;) {
          const next = await stream.next()
          if (next.done === true) return next.value
          if (!isCurrent()) return vaultChanged
          const change = readRevision(next.value)
          if (!change.ok) return change.error
          yield change.value
        }
      } finally {
        await stream.return(null)
      }
    },
  }
}
