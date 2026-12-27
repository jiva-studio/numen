/** What the phone says of the number of recovery words typed so far. */
import { describe, expect, it } from 'vitest'
import { getWordCountNote } from './getWordCountNote'

describe('getWordCountNote', () => {
  it('says nothing before a word is typed', () => {
    expect(getWordCountNote(' \n')).toBe('')
  })

  it.each([
    [1, '1 of 12 words'],
    [11, '11 of 12 words'],
    [12, '12 of 12 words'],
    [13, '13 words: the recovery words are 12. Remove the extra words.'],
  ])('counts %i words', (count, note) => {
    expect(getWordCountNote(Array.from({ length: count }, () => 'zoo').join(' '))).toBe(note)
  })
})
