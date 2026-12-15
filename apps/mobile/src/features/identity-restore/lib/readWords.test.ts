/**
 * How the phone reads the recovery words a person typed or pasted.
 */
import { describe, expect, it } from 'vitest'
import { readWords } from './readWords'

const WORDS = [
  'abandon',
  'ability',
  'able',
  'about',
  'above',
  'absent',
  'absorb',
  'abstract',
  'absurd',
  'abuse',
  'access',
  'accident',
]

describe('readWords', () => {
  it('reads words separated by spaces', () => {
    expect(readWords(WORDS.join(' '))).toStrictEqual(WORDS)
  })

  it('reads words separated by commas and new lines, with spaces around them', () => {
    expect(readWords(`${WORDS.slice(0, 6).join(', ')}\n ${WORDS.slice(6).join(',')}\n`)).toStrictEqual(WORDS)
  })

  it('drops the numbers of a numbered list', () => {
    const numbered = WORDS.map((word, index) => (index % 2 === 0 ? `${index + 1}. ${word}` : `${index + 1}) ${word}`))

    expect(readWords(numbered.join('\n'))).toStrictEqual(WORDS)
  })

  it('reads words in capitals as lower case', () => {
    expect(readWords(WORDS.map((word) => word.toUpperCase()).join(' '))).toStrictEqual(WORDS)
  })

  it('reads no word in an empty text', () => {
    expect(readWords('  \n ')).toStrictEqual([])
  })
})
