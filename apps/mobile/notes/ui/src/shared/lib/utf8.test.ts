import { describe, expect, it } from 'vitest'
import { cutText, getByteLength } from './utf8'

describe('cutText', () => {
  it('returns a text that fits as it is', () => {
    expect(cutText('грядка', 12)).toBe('грядка')
  })

  it.each([
    ['a letter of two bytes', 'грядка', 11, 'грядк'],
    ['an emoji of four bytes', 'beds🌱', 7, 'beds'],
  ])('leaves out %s that does not fit whole', (_, text, maxBytes, cut) => {
    expect(cutText(text, maxBytes)).toBe(cut)
    expect(getByteLength(cut)).toBeLessThanOrEqual(maxBytes)
  })
})
