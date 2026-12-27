/** How the recovery words are read from the text a person typed or pasted. */
import { describe, expect, it } from 'vitest'
import { parseRecoveryWords } from './recoveryWords'

const WORDS = ['legal', 'winner', 'thank', 'year']

const createList = (formatNumber: (position: number) => string, separator = '\n'): string =>
  WORDS.map((word, index) => `${formatNumber(index + 1)}${word}`).join(separator)

describe('parseRecoveryWords', () => {
  it.each([
    ['spaces', 'legal winner  thank year'],
    ['tabs', 'legal\twinner\tthank\tyear'],
    ['line breaks', 'legal\nwinner\nthank\nyear\n'],
    ['line breaks of Windows', 'legal\r\nwinner\r\nthank\r\nyear\r\n'],
    ['commas', 'legal,winner,thank,year,'],
    ['commas and white space', ' legal, winner,\n thank , year '],
  ])('reads words separated by %s', (_, text) => {
    expect(parseRecoveryWords(text)).toStrictEqual(WORDS)
  })

  it.each([
    ['a dot', '.'],
    ['a bracket', ')'],
    ['a colon', ':'],
    ['nothing', ''],
  ])('drops numbers followed by %s, attached to the word or apart from it', (_, mark) => {
    expect(parseRecoveryWords(createList((position) => `${position}${mark}`))).toStrictEqual(WORDS)
    expect(parseRecoveryWords(createList((position) => `${position}${mark} `))).toStrictEqual(WORDS)
  })

  it('drops numbers of two digits', () => {
    expect(parseRecoveryWords('11.legal 12. winner')).toStrictEqual(['legal', 'winner'])
  })

  it('drops numbers alone on a line', () => {
    expect(parseRecoveryWords(createList((position) => `${position}\n`))).toStrictEqual(WORDS)
  })

  it('drops the numbers of a list on one line', () => {
    expect(parseRecoveryWords(createList((position) => `${position}:`, ', '))).toStrictEqual(WORDS)
  })

  it('reads capitals as lower case', () => {
    expect(parseRecoveryWords('LEGAL Winner 3.THANK year')).toStrictEqual(WORDS)
  })

  it.each(['', '  \n ', ',', '1. 2) 3: 4'])('reads no word in %j', (text) => {
    expect(parseRecoveryWords(text)).toStrictEqual([])
  })
})
