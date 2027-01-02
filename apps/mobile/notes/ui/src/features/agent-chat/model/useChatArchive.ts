import type { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import { shallowRef, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { Chat, ChatTurn, RunReplies } from '../lib/chat'
import { isSameTranscript, restoreRuns } from './restoreRuns'
import { formatChatDate } from '../lib/chatList'
import { useChatCatalogue } from './useChatCatalogue'

type History = chathistory.ChatHistoryApi
type OpenPage = chathistory.MessagePage
type MessageWindow = Pick<OpenPage, 'hasEarlier' | 'hasLater'> & { readonly chatId: string }
const PAGE_SIZE = 20
const MAX_MESSAGES = PAGE_SIZE * 3

/** What the agent wrote in a finished reply, nothing for a message of the person. */
function getReplyWords({ role, status, text }: chathistory.SavedMessage): Pick<ChatTurn, 'replyText'> {
  return role === 'assistant' && status !== 'pending' && text ? { replyText: text } : {}
}

function readTurn(message: chathistory.SavedMessage, previous: readonly ChatTurn[]): ChatTurn {
  const local = previous.find((turn) => turn.messageId === message.messageId)
  const text =
    [message.text, message.error].filter(Boolean).join('\n') ||
    (message.isInterrupted || message.status === 'interrupted' ? t('chat.chatInterrupted') : '')
  const interruption = message.isInterrupted ? { runId: message.runId } : undefined
  return {
    ...(local?.run === message.runId ? local : {}),
    isMine: message.role === 'user',
    messageId: message.messageId,
    text,
    ...(interruption ? { interruption } : {}),
    ...getReplyWords(message),
  }
}

function readChat(page: OpenPage, previous: readonly Chat[]): Chat {
  const { chatId, title, lastMessageAt } = page.chat
  const turns = previous.find((chat) => chat.id === chatId)?.turns ?? []
  return {
    id: chatId,
    title,
    when: formatChatDate(lastMessageAt),
    turns: page.messages.map((message) => readTurn(message, turns)),
  }
}

function readSelectedPage(
  result: Result<OpenPage, chathistory.HistoryError>,
  messageId?: string,
): Result<OpenPage, string> {
  if (!result.ok)
    return asFailure(
      result.error.code === 'not_found' ? t('chat.chatUnavailable') : result.error.message,
    )
  if (messageId && !result.value.messages.some((message) => message.messageId === messageId))
    return asFailure(t('chat.chatUnavailable'))
  return result
}

function getAdjacentQuery(
  page: MessageWindow,
  turns: readonly ChatTurn[],
  side: 'earlier' | 'later',
) {
  const { chatId } = page
  if (side === 'earlier') {
    const first = turns.at(0)
    return first?.messageId && page.hasEarlier ? { chatId, beforeId: first.messageId } : undefined
  }
  const last = turns.at(-1)
  return last?.messageId && page.hasLater ? { chatId, afterId: last.messageId } : undefined
}

/** The messages of one chat on the screen, and what reading more of them works with. */
interface OpenWindow {
  readonly history: History
  readonly chats: Ref<readonly Chat[]>
  readonly opened: Ref<MessageWindow | null>
  readonly catalogue: ReturnType<typeof useChatCatalogue>
  readonly getRequest: () => number
  readonly show: (chat: Chat, hasEarlier: boolean, hasLater: boolean) => void
  readonly restore: (page: OpenPage) => void
}

async function loadAdjacent(window: OpenWindow, side: 'earlier' | 'later'): Promise<void> {
  const { history, chats, opened, catalogue, getRequest, show, restore } = window
  const current = opened.value
  if (!current) return
  const { chatId } = current
  const request = getRequest()
  const chat = chats.value.find((one) => one.id === chatId)
  if (!chat) return
  const query = getAdjacentQuery(current, chat.turns, side)
  if (!query) return
  const result = await history.getMessages({ ...query, limit: PAGE_SIZE })
  if (request !== getRequest() || current !== opened.value) return
  const latest = chats.value.find((one) => one.id === chatId)
  if (!latest || !isSameTranscript(latest.turns, chat.turns)) return
  if (!result.ok) {
    catalogue.error.value = result.error
    return
  }
  const joined = join(latest, current, result.value, side === 'earlier')
  if (!joined) return
  show(joined.chat, joined.hasEarlier, joined.hasLater)
  restore(result.value)
}

async function readLatest(
  window: OpenWindow,
  chatId: string,
  since: number,
): Promise<Result<readonly ChatTurn[] | undefined, string>> {
  const { history, chats, opened, getRequest, show, restore } = window
  const request = getRequest()
  const current = opened.value
  const result = await history.getMessages({ chatId, limit: PAGE_SIZE })
  if (!result.ok)
    return result.error.code === 'not_found' ? asValue(undefined) : asFailure(result.error.message)
  const page = result.value
  if (Date.parse(page.chat.lastMessageAt) < since) return asValue(undefined)
  const chat = readChat(page, chats.value)
  if (request === getRequest() && current === opened.value) {
    show(chat, page.hasEarlier, page.hasLater)
    restore(page)
  }
  return asValue(chat.turns)
}

/** A list request reads only summaries. A transcript is fetched for the selected chat. */
export function useChatArchive(
  history: History,
  chats: Ref<readonly Chat[]>,
  sources: {
    readonly readRunReplies: (runs: readonly string[], since: number) => Promise<RunReplies>
  },
) {
  const restore = (page: OpenPage): void =>
    runInBackground(restoreRuns(chats, page, sources.readRunReplies), reportFailure)
  const opened = shallowRef<MessageWindow | null>(null)
  let openRequest = 0
  const catalogue = useChatCatalogue(history, chats, (chatId) => {
    if (opened.value?.chatId === chatId) opened.value = null
    openRequest++
  })

  function show(chat: Chat, hasEarlier: boolean, hasLater: boolean) {
    opened.value = { chatId: chat.id, hasEarlier, hasLater }
    chats.value = [chat]
  }

  function append(chat: Chat) {
    const current = opened.value
    const hasEarlier = current?.chatId === chat.id && current.hasEarlier
    show(
      { ...chat, turns: chat.turns.slice(-MAX_MESSAGES) },
      hasEarlier || chat.turns.length > MAX_MESSAGES,
      false,
    )
  }

  async function open(
    selection: chathistory.MessageQuery,
    isCurrent: () => boolean = () => true,
  ): Promise<Result<Chat, string>> {
    const request = ++openRequest
    const previous = chats.value.find((chat) => chat.id === selection.chatId)
    const result = await history.getMessages({ ...selection, limit: PAGE_SIZE })
    if (request !== openRequest || !isCurrent()) return asFailure(t('chat.chatSelectionChanged'))
    const page = readSelectedPage(result, selection.messageId)
    if (!page.ok) return page
    const current = chats.value.find((chat) => chat.id === selection.chatId)
    if (!isSameTranscript(previous?.turns, current?.turns))
      return asFailure(t('chat.chatSelectionChanged'))
    const chat = readChat(page.value, chats.value)
    show(chat, page.value.hasEarlier, page.value.hasLater)
    restore(page.value)
    return asValue(chat)
  }

  const window: OpenWindow = {
    history,
    chats,
    opened,
    catalogue,
    getRequest: () => openRequest,
    show,
    restore,
  }

  return {
    catalogue,
    opened,
    append,
    open,
    readTarget: (
      target: { readonly chatId: string; readonly messageId?: string },
      isCurrent: () => boolean,
    ) => readTarget(open, target, isCurrent),
    /**
     * Reads the latest messages of the chat and shows them unless another chat was opened meanwhile. Resolves to
     * undefined when the chat was deleted or its last message is older than `since`, in milliseconds since the epoch.
     */
    readLatest: (chatId: string, since: number) => readLatest(window, chatId, since),
    loadEarlier: () => loadAdjacent(window, 'earlier'),
    loadLater: () => loadAdjacent(window, 'later'),
  }
}

async function readTarget(
  open: ReturnType<typeof useChatArchive>['open'],
  target: { readonly chatId: string; readonly messageId?: string },
  isCurrent: () => boolean,
): Promise<Result<undefined, string>> {
  const selection = target.messageId
    ? { chatId: target.chatId, messageId: target.messageId }
    : { chatId: target.chatId }
  const result = await open(selection, isCurrent)
  return result.ok ? asValue(undefined) : result
}

function join(chat: Chat, current: MessageWindow, adjacent: OpenPage, before: boolean) {
  const existing = new Set(chat.turns.map((turn) => turn.messageId))
  if (adjacent.messages.some((message) => existing.has(message.messageId))) return
  const added = readChat(adjacent, [chat])
  const turns = before ? [...added.turns, ...chat.turns] : [...chat.turns, ...added.turns]
  const dropped = turns.length > MAX_MESSAGES
  return {
    chat: { ...added, turns: before ? turns.slice(0, MAX_MESSAGES) : turns.slice(-MAX_MESSAGES) },
    hasEarlier: before ? adjacent.hasEarlier : current.hasEarlier || dropped,
    hasLater: before ? current.hasLater || dropped : adjacent.hasLater,
  }
}
