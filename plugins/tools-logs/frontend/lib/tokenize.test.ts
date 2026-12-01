import { describe, expect, it } from 'vitest'
import { tokenizeJson, tokenizeSql } from './tokenize'

describe('tokenizeSql', () => {
  it('returns an empty list for empty input', () => {
    expect(tokenizeSql('')).toStrictEqual([])
  })

  it('merges adjacent plain tokens and preserves leading and trailing plain text', () => {
    expect(tokenizeSql('foo bar')).toStrictEqual([{ kind: 'plain', text: 'foo bar' }])
    expect(tokenizeSql('  SELECT   ')).toStrictEqual([
      { kind: 'plain', text: '  ' },
      { kind: 'keyword', text: 'SELECT' },
      { kind: 'plain', text: '   ' },
    ])
  })

  it('classifies SQL keywords, identifiers with digits, numbers, strings, placeholders, punctuation, and comments', () => {
    const input = `  select col1, 42, 3.14, 'it''s', "a""b", ? + 1 -- end\n   `
    expect(tokenizeSql(input)).toStrictEqual([
      { kind: 'plain', text: '  ' },
      { kind: 'keyword', text: 'select' },
      { kind: 'plain', text: ' col1' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'number', text: '42' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'number', text: '3.14' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'string', text: "'it''s'" },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'string', text: '"a""b"' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'type', text: '?' },
      { kind: 'plain', text: ' ' },
      { kind: 'punctuation', text: '+' },
      { kind: 'plain', text: ' ' },
      { kind: 'number', text: '1' },
      { kind: 'plain', text: ' ' },
      { kind: 'comment', text: '-- end' },
      { kind: 'plain', text: '\n   ' },
    ])
  })

  it('classifies a single minus operator as punctuation and not a comment', () => {
    expect(tokenizeSql('a - b')).toStrictEqual([
      { kind: 'plain', text: 'a ' },
      { kind: 'punctuation', text: '-' },
      { kind: 'plain', text: ' b' },
    ])
  })
})

describe('tokenizeJson', () => {
  it('returns an empty list for empty input', () => {
    expect(tokenizeJson('')).toStrictEqual([])
  })

  it('classifies keys with optional spaces before colon, strings, booleans, null, numbers, punctuation, and plain gaps', () => {
    const input = '  {"a" : "x", "b": [true, false, null, -7, 3.5, 1e+2]}  '
    expect(tokenizeJson(input)).toStrictEqual([
      { kind: 'plain', text: '  ' },
      { kind: 'punctuation', text: '{' },
      { kind: 'key', text: '"a"' },
      { kind: 'plain', text: ' ' },
      { kind: 'punctuation', text: ':' },
      { kind: 'plain', text: ' ' },
      { kind: 'string', text: '"x"' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'key', text: '"b"' },
      { kind: 'punctuation', text: ':' },
      { kind: 'plain', text: ' ' },
      { kind: 'punctuation', text: '[' },
      { kind: 'type', text: 'true' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'type', text: 'false' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'type', text: 'null' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'number', text: '-7' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'number', text: '3.5' },
      { kind: 'punctuation', text: ',' },
      { kind: 'plain', text: ' ' },
      { kind: 'number', text: '1e+2' },
      { kind: 'punctuation', text: ']}' },
      { kind: 'plain', text: '  ' },
    ])
  })
})
