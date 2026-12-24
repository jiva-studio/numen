import { describe, expect, it } from 'vitest'
import { readReplyLinkPath } from './replyLinks'

describe('a reply link on the phone', () => {
  it.each([
    'numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801',
    'numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801/ad202bda-c58c-4fbb-b70f-0612fdcfeb93',
    'numen://chat/missing?start=1&length=4',
  ])('reserves %s for the chat reader', (href) => {
    expect(readReplyLinkPath(href, [])).toBeUndefined()
  })

  it('keeps the file path of a book passage', () => {
    expect(readReplyLinkPath('numen:library%2FA%20Book.pdf?start=62690&length=1246', [])).toBe(
      'library/A Book.pdf',
    )
  })
})
