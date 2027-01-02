import { describe, expect, it } from 'vitest'
import { createTypedWords, getLastAnimation, updateWords, type TypedWord } from './typing'

function createIds() {
  let lastId = 0
  return () => ++lastId
}

describe('the words of a dictation', () => {
  it('keeps a finished word and a waiting word when the same text arrives again', () => {
    const createId = createIds()
    const before = createTypedWords('buy', createId)
    const words = updateWords(before, 'buy peas', { now: 1000, createId })
    const again = updateWords(words, 'buy peas', { now: 1060, createId })
    expect(again[0]).toBe(before[0])
    expect(again[1]).toStrictEqual(words[1])
    expect(again[1]!.letters.map(({ text }) => text).join('')).toBe(' peas')
    expect(again[1]!.letters.map(({ startAt }) => startAt)).toEqual([1000, 1060, 1120, 1180, 1240])
  })

  it('keeps a word whose last letter starts exactly as the text arrives again', () => {
    const createId = createIds()
    const words = updateWords([], 'buy', { now: 1000, createId })
    const again = updateWords(words, 'buy', { now: 1120, createId })
    expect(again[0]).toBe(words[0])
  })

  it('keeps later letters waiting after the first letter has finished', () => {
    const createId = createIds()
    const words = updateWords([], 'buy', { now: 1000, createId })
    const again = updateWords(words, 'buy', { now: 1250, createId })
    expect(again[0]!.letters).toStrictEqual(words[0]!.letters)
    expect(getLastAnimation(again, 1250)).toEqual({ id: words[0]!.letters[2]!.id, endAt: 1370 })
    expect(getLastAnimation(again, 1370)).toBeUndefined()
  })

  it('revises an inserted word once the word after it has started', () => {
    const createId = createIds()
    const words = updateWords([], 'buy peas', { now: 1000, createId })
    const inserted = updateWords(words, 'buy red peas', { now: 1180, createId })
    expect(inserted[1]).toMatchObject({ text: ' red', revisedAt: 1180, letters: [] })
    const waiting = updateWords(words, 'buy red peas', { now: 1179, createId })
    expect(waiting[1]!.letters.map(({ text }) => text).join('')).toBe(' red')
  })

  it('keeps the shared letters of a correction before an already visible word', () => {
    const createId = createIds()
    const words = updateWords([], 'buy peas', { now: 1000, createId })
    const changed = updateWords(words, 'but peas', { now: 1180, createId })
    expect(changed[0]!.id).toBe(words[0]!.id)
    expect(changed[0]!.letters.slice(0, 2)).toStrictEqual(words[0]!.letters.slice(0, 2))
    expect(changed[0]!.letters[2]).toMatchObject({ text: 't', startAt: -Infinity })
  })
})

describe('the last animation', () => {
  it('keeps the later ending of the first word', () => {
    const words: TypedWord[] = [
      { id: 1, text: 'one', letters: [], revisedAt: 1100 },
      { id: 2, text: ' two', letters: [], revisedAt: 1000 },
    ]
    expect(getLastAnimation(words, 1100)).toEqual({ id: 1, endAt: 1300 })
  })

  it('names the last word when two revisions end together', () => {
    const words: TypedWord[] = [
      { id: 1, text: 'one', letters: [], revisedAt: 1000 },
      { id: 2, text: ' two', letters: [], revisedAt: 1000 },
    ]
    expect(getLastAnimation(words, 1100)).toEqual({ id: 2, endAt: 1200 })
  })
})
