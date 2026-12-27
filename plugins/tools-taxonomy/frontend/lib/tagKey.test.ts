import { describe, expect, it } from 'vitest'
import { getTagKey } from './tagKey'

describe('getTagKey', () => {
  it('ignores case, the spaces around a tag, a leading hash and the spaces around a segment', () => {
    expect(getTagKey(' #Projects / Web ')).toBe('projects/web')
  })

  it('ignores case in another script', () => {
    expect(getTagKey('ПОРТ')).toBe('порт')
    expect(getTagKey('Порт')).toBe('порт')
  })

  it('joins the Unicode forms of one letter', () => {
    expect(getTagKey('Café')).toBe(getTagKey('Café'))
  })

  it('preserves non-leading hashes and drops empty slash segments', () => {
    expect(getTagKey('a#b')).toBe('a#b')
    expect(getTagKey('a//b')).toBe('a/b')
    expect(getTagKey('/a/ /b/')).toBe('a/b')
  })
})
