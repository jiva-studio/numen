/**
 * Links written into prose.
 */
import { describe, expect, it } from 'vitest'
import { parseLinkTarget, parseVaultFileLink, extractLinkTargets } from './links'

const remuna = { path: 'library/A Book.pdf', start: 62690, length: 1246 }

const REMUNA = 'numen:library%2FA%20Book.pdf?start=62690&length=1246'

describe('chat addresses in an answer', () => {
  it.each([
    'numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801',
    'numen://chat/a0bc98ef-5049-4a38-8ce4-67c774afa801/ad202bda-c58c-4fbb-b70f-0612fdcfeb93',
    'numen://chat/missing',
    'numen://chat/invalid?start=1&length=4',
  ])('reserves %s for the chat reader', (href) => {
    expect(parseLinkTarget(href)).toBeNull()
    expect(parseVaultFileLink(href)).toBeNull()
    expect(extractLinkTargets(`[discussion](${href})`)).toEqual([])
  })
})

describe('a link to a target', () => {
  it('reads back as the target the agent wrote it from', () => {
    expect(parseLinkTarget(REMUNA)).toStrictEqual(remuna)
    expect(parseLinkTarget('numen:book.pdf?start=0&length=5')).toStrictEqual({
      path: 'book.pdf',
      start: 0,
      length: 5,
    })
  })

  it('reads the path from an address with readable letters and from one escaped whole', () => {
    const target = { path: 'Книги/Морской атлас (2).pdf', start: 40, length: 20 }
    const readable = 'numen:Книги/Морской%20атлас%20%282%29.pdf?start=40&length=20'
    const escaped = `numen:${encodeURIComponent(target.path)}?start=40&length=20`

    for (const href of [readable, encodeURI(decodeURI(readable)), escaped]) {
      expect(parseLinkTarget(href)).toStrictEqual(target)
    }
    expect(extractLinkTargets(`See [the reefs](${readable}).`)).toStrictEqual([target])
  })

  it('is nothing where the link is not one of ours', () => {
    for (const href of ['https://example.com/page', 'notes/entropy.md', '']) {
      expect(parseLinkTarget(href)).toBeNull()
    }
  })

  it('is nothing where the scheme is not ours, whatever follows it', () => {
    expect(parseLinkTarget('https:book.pdf?start=1&length=2')).toBeNull()
  })

  it('is nothing where it names no span of the text', () => {
    for (const href of [
      'numen:library%2FA%20Book.pdf',
      'numen:library%2FA%20Book.pdf?start=1&length=0',
      'numen:library%2FA%20Book.pdf?start=-2&length=8',
      'numen:?start=1&length=2',
      'numen:library%2FA%20Book.pdf?start=one&length=2',
    ]) {
      expect(parseLinkTarget(href)).toBeNull()
    }
  })
})

describe('the targets a piece of prose links to', () => {
  it('are read off the marks, in the order they are written', () => {
    const text =
      'He went to [Remuna](numen:book.pdf?start=100&length=20) and later to ' +
      '[Govardhan](numen:book.pdf?start=900&length=30).'

    expect(extractLinkTargets(text)).toStrictEqual([
      { path: 'book.pdf', start: 100, length: 20 },
      { path: 'book.pdf', start: 900, length: 30 },
    ])
  })

  it('name one target once, however often it is linked', () => {
    const text =
      '[there](numen:book.pdf?start=100&length=20) and [there again](numen:book.pdf?start=100&length=20)'

    expect(extractLinkTargets(text)).toHaveLength(1)
  })

  it('are none where the prose links to nothing of ours', () => {
    expect(extractLinkTargets('Read [the site](https://example.com) about it.')).toStrictEqual([])
  })

  it('are what has been written so far while an answer is still arriving', () => {
    expect(
      extractLinkTargets('He went to [Remuna](numen:book.pdf?start=100&length=20) and then'),
    ).toHaveLength(1)
  })

  it('name two targets apart when only one of path, start or length differs', () => {
    const text = [
      '[a](numen:book.pdf?start=100&length=20)',
      '[b](numen:other.pdf?start=100&length=20)',
      '[c](numen:book.pdf?start=200&length=20)',
      '[d](numen:book.pdf?start=100&length=30)',
    ].join(' ')

    expect(extractLinkTargets(text)).toStrictEqual([
      { path: 'book.pdf', start: 100, length: 20 },
      { path: 'other.pdf', start: 100, length: 20 },
      { path: 'book.pdf', start: 200, length: 20 },
      { path: 'book.pdf', start: 100, length: 30 },
    ])
  })

  it('are read through the space a model leaves inside the parentheses', () => {
    expect(extractLinkTargets('[a]( numen:book.pdf?start=100&length=20 )')).toStrictEqual([
      { path: 'book.pdf', start: 100, length: 20 },
    ])
    expect(extractLinkTargets('[a]( numen:book.pdf?start=100&length=20)')).toHaveLength(1)
    expect(extractLinkTargets('[a](numen:book.pdf?start=100&length=20 )')).toHaveLength(1)
  })

  it('leave out a link of ours that names no span', () => {
    const text = '[a](numen:book.pdf) and [b](numen:book.pdf?start=-1&length=2)'
    expect(extractLinkTargets(text)).toStrictEqual([])
  })
})

describe('a link with a broken escape', () => {
  it('names no file', () => {
    expect(parseLinkTarget('numen:100%?start=1&length=2')).toBeNull()
  })
})

describe('parseVaultFileLink', () => {
  it('parses numen: links without span parameters and relative markdown note paths', () => {
    expect(parseVaultFileLink('numen:notes%2FAmazon%20river.md')).toBe('notes/Amazon river.md')
    expect(parseVaultFileLink('  numen:notes/a.md  ')).toBe('notes/a.md')
    expect(parseVaultFileLink('numen:%20notes/a.md%20')).toBe('notes/a.md')
    expect(parseVaultFileLink('notes/Amazon%20river.md')).toBe('notes/Amazon river.md')
    expect(parseVaultFileLink('./notes/Amazon%20river.md#heading')).toBe('notes/Amazon river.md')
    expect(parseVaultFileLink('.///notes/a.md')).toBe('notes/a.md')
    expect(parseVaultFileLink('/Amazon%20river.md')).toBe('Amazon river.md')
    expect(parseVaultFileLink('///notes/a.md')).toBe('notes/a.md')
    expect(parseVaultFileLink('https://example.com/page')).toBeNull()
    expect(parseVaultFileLink('#section')).toBeNull()
    expect(parseVaultFileLink('')).toBeNull()
    expect(parseVaultFileLink('   ')).toBeNull()
    expect(parseVaultFileLink('numen:?a=1')).toBeNull()
    expect(parseVaultFileLink('numen:#section')).toBeNull()
    expect(parseVaultFileLink('numen:notes/100%')).toBeNull()
    expect(parseVaultFileLink('numen:notes/a.md?view=full#section')).toBe('notes/a.md')
  })
})
