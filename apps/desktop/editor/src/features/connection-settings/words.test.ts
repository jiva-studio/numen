import { describe, expect, it } from 'vitest'
import { WORDS as words } from './words'

describe('connection words', () => {
  it('formats search, placeholder, and singular/plural index questions', () => {
    expect(words.searchValues('Model')).toBe('Search model')
    expect(words.connectionRowsValuePlaceholder('Model')).toBe('Choose or type a model')
    expect(words.connectionRowsIndexQuestion(1, 'Home')).toBe(
      'The vault will be indexed again: 1 note through Home. This can take a while and may cost money.',
    )
    expect(words.connectionRowsIndexQuestion(2, 'Home')).toBe(
      'The vault will be indexed again: 2 notes through Home. This can take a while and may cost money.',
    )
  })
})
