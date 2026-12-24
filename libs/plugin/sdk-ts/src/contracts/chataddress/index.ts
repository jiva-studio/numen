/** A chat address identifies a conversation or a message in the current vault. */
export type Address =
  | { readonly kind: 'chat'; readonly chatId: string; readonly messageId?: string }
  | { readonly kind: 'invalid' }
  | { readonly kind: 'other' }

const CHAT_NAMESPACE = /^numen:\/\/chat(?=$|[/?#\\%])/iu
const PREFIX = 'numen://chat/'
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu

/** Classify a link before resolving files. Only `other` can name a file. */
export function parse(href: string): Address {
  const address = href.trim()
  if (!CHAT_NAMESPACE.test(address)) return { kind: 'other' }
  if (!address.startsWith(PREFIX)) return { kind: 'invalid' }

  const [chatId, messageId, extra] = address.slice(PREFIX.length).split('/')
  if (!chatId || !UUID.test(chatId) || extra !== undefined) return { kind: 'invalid' }
  if (messageId === undefined) return { kind: 'chat', chatId: chatId.toLowerCase() }
  if (!UUID.test(messageId)) return { kind: 'invalid' }
  return { kind: 'chat', chatId: chatId.toLowerCase(), messageId: messageId.toLowerCase() }
}
