import { describe, expect, it } from 'vitest'
import { readReplyDestination } from './replyLinks'

describe('a reply link on the phone', () => {
  it('distinguishes a chat, a message and a malformed address', () => {
    const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
    const messageId = 'ad202bda-c58c-4fbb-b70f-0612fdcfeb93'
    expect(readReplyDestination(`numen://chat/${chatId}`, [])).toStrictEqual({
      kind: 'chat',
      chatId,
    })
    expect(readReplyDestination(`numen://chat/${chatId}/${messageId}`, [])).toStrictEqual({
      kind: 'chat',
      chatId,
      messageId,
    })
    expect(readReplyDestination('numen://chat/missing', [])).toStrictEqual({ kind: 'invalid' })
  })

  it.each([
    'numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801',
    'numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801/ad202bda-c58c-4fbb-b70f-0612fdcfeb93',
    'numen://chat/missing?start=1&length=4',
  ])('reserves %s for the chat reader', (href) => {
    expect(readReplyDestination(href, []).kind).not.toBe('file')
  })

  it('keeps the file path of a book passage', () => {
    expect(readReplyDestination('numen:library%2FA%20Book.pdf?start=62690&length=1246', [])).toStrictEqual({
      kind: 'file',
      path: 'library/A Book.pdf',
    })
  })
})
