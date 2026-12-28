import { describe, expect, it } from 'vitest'
import { isSameTextVersion } from './fingerprint'

describe('whether two versions of a file have one text', () => {
  it.each([
    ['one version', '12:3:ab:text 100 Deck.md', '12:3:ab:text 100 Deck.md', true],
    ['its properties changed', '12:3:ab:text 100 Deck.md', '19:4:cd:text 200 Deck.md', true],
    ['its file renamed', '12:3:ab:text 100 Deck.md', '12:3:ab:text 100 A deck.md', true],
    ['its text changed', '12:3:ab:text 100 Deck.md', '12:4:cd:other 200 Deck.md', false],
    ['no text hash', '12:3:ab 100 Deck.md', '12:4:ab 100 Deck.md', false],
  ])('%s', (_name, one, other, isSame) => {
    expect(isSameTextVersion(one, other)).toBe(isSame)
  })
})
