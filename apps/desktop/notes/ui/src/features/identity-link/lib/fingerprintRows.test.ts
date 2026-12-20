import { describe, expect, it } from 'vitest'
import { splitInRows } from './fingerprintRows'

describe('the rows of a fingerprint', () => {
  it('puts four groups in each row', () => {
    expect(splitInRows('1111 2222 3333 4444 5555 6666 7777 8888')).toStrictEqual([
      '1111 2222 3333 4444',
      '5555 6666 7777 8888',
    ])
  })

  it('keeps a short last row and ignores extra spaces', () => {
    expect(splitInRows(' AAAA  BBBB CCCC DDDD EEEE ')).toStrictEqual([
      'AAAA BBBB CCCC DDDD',
      'EEEE',
    ])
  })

  it('has no row for an empty fingerprint', () => {
    expect(splitInRows('')).toStrictEqual([])
  })
})
