import { describe, expect, it } from 'vitest'
import { countBytes, getUnitOffset } from './bytes'

describe('countBytes and getUnitOffset', () => {
  it('counts ASCII character as one byte', () => {
    expect(countBytes('abc')).toBe(3)
    expect(getUnitOffset('abcdef', 3)).toBe(3)
  })

  it('counts multi-byte UTF-8 sequences', () => {
    expect(countBytes('да')).toBe(4)
    expect(countBytes('सत्य')).toBe(12)

    expect(getUnitOffset('дальше', 4)).toBe(2)
    expect(getUnitOffset('सत्यम्', 6)).toBe(2)
  })

  it('aligns to character boundaries when byte offset falls inside a character', () => {
    expect(getUnitOffset('सत्य', 4)).toBe(1)
    expect(getUnitOffset('सत्य', 5)).toBe(1)
    expect(getUnitOffset('सत्य', 6)).toBe(2)
  })

  it('counts surrogate pairs as two UTF-16 code units', () => {
    expect(countBytes('𑀓')).toBe(4)
    expect(getUnitOffset('𑀓a', 4)).toBe(2)
    expect(getUnitOffset('𑀓a', 5)).toBe(3)
  })

  it('returns zero for non-positive byte offsets', () => {
    expect(getUnitOffset('सत्य', 0)).toBe(0)
    expect(getUnitOffset('सत्य', -3)).toBe(0)
    expect(getUnitOffset('', 5)).toBe(0)
  })

  it('clamps to string length when byte offset exceeds content length', () => {
    expect(getUnitOffset('да', 99)).toBe(2)
  })
})
