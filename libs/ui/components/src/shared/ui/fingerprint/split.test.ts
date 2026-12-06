import { describe, expect, it } from 'vitest'
import { splitFingerprint, splitShortFingerprint } from './split'

describe('splitting a fingerprint', () => {
  it('keeps the last two groups in the tail', () => {
    expect(splitFingerprint('F9D2 40ED 59AF 4B0D 55BB 09D1 D750 C8AD')).toEqual({
      head: 'F9D2 40ED 59AF 4B0D 55BB 09D1',
      tail: ' D750 C8AD',
    })
  })

  it('puts a short value wholly in the tail', () => {
    expect(splitFingerprint('D750 C8AD')).toEqual({ head: '', tail: 'D750 C8AD' })
    expect(splitFingerprint('')).toEqual({ head: '', tail: '' })
  })
})

describe('splitShortFingerprint', () => {
  it('separates the first and the last group from the ones between them', () => {
    expect(splitShortFingerprint('44FB 9B81 C6DB 1F6A')).toEqual({
      first: '44FB',
      middle: '9B81 C6DB',
      last: '1F6A',
    })
  })

  it('keeps a value of two groups whole', () => {
    expect(splitShortFingerprint('44FB 1F6A')).toEqual({ first: '44FB 1F6A', middle: '', last: '' })
  })
})
