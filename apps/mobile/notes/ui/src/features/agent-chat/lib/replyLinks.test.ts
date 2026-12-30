import { describe, expect, it } from 'vitest'
import { createVaultFile } from '@/entities/file'
import {
  findNoteAddresses,
  getReplyLinkPieces,
  getUnresolvedReplyLinks,
  readReplyDestination,
} from './replyLinks'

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
    expect(
      readReplyDestination('numen:library%2FA%20Book.pdf?start=62690&length=1246', []),
    ).toStrictEqual({
      kind: 'file',
      path: 'library/A Book.pdf',
    })
  })
})

describe('a wikilink in a reply', () => {
  const FILES = [
    'Peas.md',
    'Tea: green.md',
    'Beds/Kale.md',
    'Beds/Ёлка.md'.normalize('NFD'),
    'North/Plan.md',
    'South/Plan.md',
  ].map((path) => createVaultFile(path, true, false))

  const follow = (text: string) =>
    getReplyLinkPieces(text, FILES).map((piece) => {
      const target = readReplyDestination(piece.href, FILES)
      return [piece.text, target.kind === 'file' ? target.path : target.kind]
    })

  it.each([
    ['a colon in the title', 'Drink: [[Tea: green]]', 'Tea: green', 'Tea: green.md'],
    ['a heading', '[[Peas#Rows]]', 'Peas#Rows', 'Peas.md'],
    ['a path without the extension', '[[Beds/Kale]]', 'Beds/Kale', 'Beds/Kale.md'],
    ['another case', '[[peas]]', 'peas', 'Peas.md'],
    ['another Unicode form', '[[Ёлка]]', 'Ёлка', 'Beds/Ёлка.md'.normalize('NFD')],
    ['an empty alias', '[[Peas|]]', 'Peas', 'Peas.md'],
    ['an alias with a colon', '[[Peas|Sow: peas]]', 'Sow: peas', 'Peas.md'],
    ['a bar escaped in a table', '| [[Peas\\|sow]] |', 'sow', 'Peas.md'],
  ])('opens the note by %s', (_name, text, shown, path) => {
    expect(follow(text)).toStrictEqual([[shown, path]])
  })

  it('opens the first of the notes that share the title', () => {
    expect(follow('[[Plan]]')).toStrictEqual([['Plan', 'North/Plan.md']])
  })

  it('opens the note of an identifier and shows its title or the alias', () => {
    const paths = new Map([['note://01PLAN', 'South/Plan.md']])
    const text = '[[note://01PLAN]] [[note://01PLAN|the plan]] | [[note://01PLAN\\|bed]] |'
    const pieces = getReplyLinkPieces(text, FILES, paths)

    expect(pieces.map((piece) => piece.text)).toStrictEqual(['Plan', 'the plan', 'bed'])
    for (const { href } of pieces)
      expect(readReplyDestination(href, FILES)).toStrictEqual({
        kind: 'file',
        path: 'South/Plan.md',
      })
    expect(getUnresolvedReplyLinks(pieces)).toStrictEqual([])
  })

  it('is a link that opens nothing when no note has the identifier', () => {
    const pieces = getReplyLinkPieces('[[note://01GONE]]', FILES, new Map())

    expect(pieces.map((piece) => piece.text)).toStrictEqual(['note://01GONE'])
    expect(getUnresolvedReplyLinks(pieces)).toStrictEqual([pieces[0]?.href])
  })

  it('names the identifiers of a text and no title', () => {
    expect(findNoteAddresses('[[Peas]] [[note://01A|a]] [[note://01B]] note://01C')).toStrictEqual([
      'note://01A',
      'note://01B',
    ])
  })

  it('is a link that opens nothing when no note has the title', () => {
    const links = getReplyLinkPieces('[[Radish]] and [[Peas]]', FILES)
    expect(follow('[[Radish]]')).toStrictEqual([['Radish', 'other']])
    expect(getUnresolvedReplyLinks(links)).toStrictEqual([links[0]?.href])
  })
})
