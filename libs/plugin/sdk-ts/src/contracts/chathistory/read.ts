/** JSON returned by plugins/agents-chat-history/backend/api/chat.go. */
import { asFailure, asValue, type Result } from '@numen/result'
import type {
  ChatHit,
  ChatPage,
  ChatSummary,
  HistoryError,
  MessagePage,
  RetentionPolicy,
  RetentionPreview,
  SavedMessage,
  TurnReceipt,
  TurnStart,
} from './types'

type Fields = Readonly<Record<string, unknown>>

const isObject = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const isId = (value: unknown): value is string =>
  typeof value === 'string' && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/.test(value)

const isDate = (value: unknown): value is string =>
  typeof value === 'string' && Number.isFinite(Date.parse(value))

const isSequence = (value: unknown): value is number =>
  typeof value === 'number' && Number.isSafeInteger(value) && value >= 0

const isStatus = (value: unknown): value is SavedMessage['status'] =>
  value === 'pending' ||
  value === 'completed' ||
  value === 'stopped' ||
  value === 'interrupted' ||
  value === 'failed'

const invalidAnswer: HistoryError = {
  code: 'invalid_response',
  message: 'The chat history service returned an invalid response.',
}

function isSummary(value: unknown): value is ChatSummary {
  return (
    isObject(value) &&
    isSequence(value.sourceRevision) &&
    value.sourceRevision > 0 &&
    isId(value.chatId) &&
    typeof value.title === 'string' &&
    isDate(value.createdAt) &&
    isDate(value.lastMessageAt) &&
    isDate(value.lastModifiedAt)
  )
}

function isChatHit(value: unknown, chatId: string | undefined): value is ChatHit {
  if (!isObject(value) || !isId(value.chatId) || (chatId !== undefined && value.chatId !== chatId)) {
    return false
  }
  if (typeof value.title !== 'string' || typeof value.excerpt !== 'string') return false
  if ([...value.excerpt].length > 256) return false
  return value.messageId === undefined || (isId(value.messageId) && value.excerpt !== '')
}

export function readChatHits(
  value: unknown,
  chatId: string | undefined,
): Result<{ hits: readonly ChatHit[] }, HistoryError> {
  if (
    !isObject(value) ||
    !Array.isArray(value.hits) ||
    value.hits.length > 50 ||
    !value.hits.every((hit: unknown) => isChatHit(hit, chatId))
  ) {
    return asFailure(invalidAnswer)
  }
  const hits = value.hits.map(({ chatId, messageId, title, excerpt }: ChatHit) =>
    messageId === undefined ? { chatId, title, excerpt } : { chatId, messageId, title, excerpt },
  )
  return asValue({ hits })
}

function hasMessageContent(value: Fields): boolean {
  return (
    typeof value.text === 'string' &&
    (value.at === undefined || isDate(value.at)) &&
    isStatus(value.status) &&
    typeof value.agent === 'string' &&
    typeof value.model === 'string' &&
    typeof value.error === 'string'
  )
}

function isMessage(value: unknown): value is SavedMessage {
  return (
    isObject(value) &&
    isId(value.messageId) &&
    isId(value.runId) &&
    (value.parentId === '' || isId(value.parentId)) &&
    isSequence(value.sequence) &&
    typeof value.isInterrupted === 'boolean' &&
    (value.role === 'user' || value.role === 'assistant') &&
    hasMessageContent(value)
  )
}

export function readChatPage(value: unknown): Result<ChatPage, HistoryError> {
  if (
    !isObject(value) ||
    !isSequence(value.revision) ||
    typeof value.nextCursor !== 'string' ||
    !Array.isArray(value.chats) ||
    !value.chats.every(isSummary)
  ) {
    return asFailure(invalidAnswer)
  }
  const chats = value.chats.map(({ chatId, title, createdAt, lastMessageAt, lastModifiedAt, sourceRevision }) => ({
    chatId,
    sourceRevision,
    title,
    createdAt,
    lastMessageAt,
    lastModifiedAt,
  }))
  return asValue({ chats, revision: value.revision, nextCursor: value.nextCursor })
}

export function readMessagePage(value: unknown, chatId: string): Result<MessagePage, HistoryError> {
  if (
    !isObject(value) ||
    !isSummary(value.chat) ||
    value.chat.chatId !== chatId ||
    !isSequence(value.revision) ||
    typeof value.hasEarlier !== 'boolean' ||
    typeof value.hasLater !== 'boolean' ||
    !Array.isArray(value.messages) ||
    !value.messages.every(isMessage)
  ) {
    return asFailure(invalidAnswer)
  }
  return asValue({
    chat: value.chat,
    messages: value.messages,
    revision: value.revision,
    hasEarlier: value.hasEarlier,
    hasLater: value.hasLater,
  })
}

export function readReceipt(value: unknown, start: TurnStart): Result<TurnReceipt, HistoryError> {
  if (
    !isObject(value) ||
    value.chatId !== start.chatId ||
    value.runId !== start.runId ||
    value.answerId !== start.answerId ||
    !isSequence(value.revision) ||
    typeof value.isStarted !== 'boolean'
  ) {
    return asFailure(invalidAnswer)
  }
  return asValue({
    chatId: start.chatId,
    runId: start.runId,
    answerId: start.answerId,
    revision: value.revision,
    isStarted: value.isStarted,
  })
}

export function readRevision(value: unknown): Result<{ revision: number }, HistoryError> {
  return isObject(value) && isSequence(value.revision)
    ? asValue({ revision: value.revision })
    : asFailure(invalidAnswer)
}

export function readAcknowledgement(value: unknown): Result<Record<string, never>, HistoryError> {
  return isObject(value) && Object.keys(value).length === 0
    ? asValue({})
    : asFailure(invalidAnswer)
}

export function readRetentionPolicy(value: unknown): Result<RetentionPolicy, HistoryError> {
  if (!isObject(value) || !isSequence(value.count)) return asFailure(invalidAnswer)
  if (value.unit === 'forever' && value.count === 0) return asValue({ unit: 'forever', count: 0 })
  if ((value.unit === 'days' || value.unit === 'months') && value.count > 0) {
    return asValue({ unit: value.unit, count: value.count })
  }
  return asFailure(invalidAnswer)
}

export function readRetentionPreview(value: unknown): Result<RetentionPreview, HistoryError> {
  if (!isObject(value) || typeof value.token !== 'string' || !value.token || !isSequence(value.affectedCount)) {
    return asFailure(invalidAnswer)
  }
  return asValue({ token: value.token, affectedCount: value.affectedCount })
}
