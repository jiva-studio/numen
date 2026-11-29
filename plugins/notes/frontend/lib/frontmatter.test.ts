import { describe, expect, it } from 'vitest'
import { parseFrontmatter } from './frontmatter'

describe('parseFrontmatter', () => {
  it('returns empty data when no frontmatter exists', () => {
    const text = '# Hello world\nThis is a note.'
    const result = parseFrontmatter(text)
    expect(result.data).toStrictEqual({})
    expect(result.content).toBe(text)
  })

  it('parses valid frontmatter keys and values', () => {
    const text = `---
title: My First Note
tags: note
pinned: true
order: 42
---
# Content starts here`

    const result = parseFrontmatter(text)
    expect(result.data).toStrictEqual({
      title: 'My First Note',
      tags: 'note',
      pinned: true,
      order: 42,
    })
    expect(result.content).toBe('# Content starts here')
  })

  it('handles unclosed frontmatter gracefully', () => {
    const text = '---\ntitle: Missing closing delimiter\nNo closing'
    const result = parseFrontmatter(text)
    expect(result.data).toStrictEqual({})
    expect(result.content).toBe(text)
  })

  it('parses booleans, null, decimals, negatives, and quoted values', () => {
    const text = [
      '---',
      'draft: false',
      'parent: null',
      'pi: 3.14',
      'temp: -7.5',
      'prefixed: v1.2',
      'suffixed: 1.5x',
      'nonDigits: 1.ab',
      'doubleQuoted: "hello world"',
      "singleQuoted: 'single value'",
      'openDouble: "unclosed',
      'closeDouble: unclosed"',
      "openSingle: 'unclosed",
      "closeSingle: unclosed'",
      'mixedQuotes: "mismatch\'',
      '---',
      'Body',
    ].join('\n')

    const result = parseFrontmatter(text)
    expect(result.data).toStrictEqual({
      draft: false,
      parent: null,
      pi: 3.14,
      temp: -7.5,
      prefixed: 'v1.2',
      suffixed: '1.5x',
      nonDigits: '1.ab',
      doubleQuoted: 'hello world',
      singleQuoted: 'single value',
      openDouble: '"unclosed',
      closeDouble: 'unclosed"',
      openSingle: "'unclosed",
      closeSingle: "unclosed'",
      mixedQuotes: '"mismatch\'',
    })
    expect(result.content).toBe('Body')
  })

  it('supports CRLF delimiters, trailing spaces on closing delimiter, and EOF closing', () => {
    const crlf = '---\r\ntitle: Windows\r\n---\r\nBody'
    expect(parseFrontmatter(crlf)).toStrictEqual({
      data: { title: 'Windows' },
      content: 'Body',
    })

    const spacedClose = '---\ntitle: Spaced\n---   \nBody'
    expect(parseFrontmatter(spacedClose)).toStrictEqual({
      data: { title: 'Spaced' },
      content: 'Body',
    })

    const eofClose = '---\ntitle: EOF\n---'
    expect(parseFrontmatter(eofClose)).toStrictEqual({
      data: { title: 'EOF' },
      content: '',
    })
  })

  it('ignores frontmatter-like blocks not at start and empty frontmatter blocks', () => {
    const midBlock = 'intro\n---\ntitle: Mid\n---\nbody'
    expect(parseFrontmatter(midBlock)).toStrictEqual({ data: {}, content: midBlock })

    const trailingCrlf = 'intro\n---\ntitle: Mid\n---\r\n'
    expect(parseFrontmatter(trailingCrlf)).toStrictEqual({ data: {}, content: trailingCrlf })

    const immediateClose = '---\n---\nBody'
    expect(parseFrontmatter(immediateClose)).toStrictEqual({ data: {}, content: immediateClose })
  })

  it('ignores comments, blank lines, lines without keys, and body key-value lines', () => {
    const text = [
      '---',
      '',
      '  # comment: ignored',
      'no colon here',
      ': leading colon',
      '  title : Indented  ',
      'lang: c#',
      '---',
      'bodyKey: bodyVal',
    ].join('\n')

    const result = parseFrontmatter(text)
    expect(result.data).toStrictEqual({
      title: 'Indented',
      lang: 'c#',
    })
    expect(result.content).toBe('bodyKey: bodyVal')
  })
})
