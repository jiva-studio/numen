import type { chathistory } from '@numen/plugin-sdk/contracts'
import { chataddress } from '@numen/plugin-sdk/contracts'
import type { ChatTarget, MessageFocus, MessageSpan } from '../types'

export interface ChatOpening {
  readonly page: chathistory.MessagePage
  readonly focus?: MessageFocus
}

export function readChatTarget(values: Readonly<Record<string, string>>): ChatTarget | undefined {
  const { chatId, messageId } = values
  const address = chataddress.parse(`numen://chat/${chatId}${messageId ? '/' + messageId : ''}`)
  if (address.kind !== 'chat') return undefined
  const revision = Number(values.revision)
  const from = Number(values.from)
  const to = Number(values.to)
  if (!messageId || !Number.isSafeInteger(revision) || revision < 1 ||
      !Number.isSafeInteger(from) || !Number.isSafeInteger(to) || from < 0 || to <= from) {
    return address
  }
  return { ...address, match: { revision, span: { from, to } } }
}

const isBoundary = (text: string, offset: number): boolean =>
  offset === 0 || offset === text.length || !/^[\uDC00-\uDFFF]/u.test(text.slice(offset))

function isSpan(text: string, { from, to }: MessageSpan): boolean {
  return (
    Number.isSafeInteger(from) &&
    Number.isSafeInteger(to) &&
    from >= 0 &&
    to > from &&
    to <= text.length &&
    isBoundary(text, from) &&
    isBoundary(text, to)
  )
}

/** A changed revision preserves the message address and invalidates its text offsets. */
export function getChatOpening(
  page: chathistory.MessagePage,
  target: ChatTarget,
): ChatOpening | undefined {
  if (page.chat.chatId !== target.chatId) return undefined
  if (!target.messageId) return { page }
  const message = page.messages.find((one) => one.messageId === target.messageId)
  if (!message) return undefined
  const { match } = target
  const focus = { messageId: message.messageId }
  if (match?.revision !== page.chat.sourceRevision || !isSpan(message.text, match.span)) return { page, focus }
  return { page, focus: { ...focus, span: match.span } }
}
