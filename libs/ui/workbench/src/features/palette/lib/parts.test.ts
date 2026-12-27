import { describe, expect, it } from 'vitest'
import { getParts } from './parts'

describe('marking why an item is here', () => {
  it('draws a line nothing remains in as one run', () => {
    expect(getParts('Entropy')).toEqual([{ text: 'Entropy', isHit: false }])
  })

  it('draws nothing at all for a line with nothing on it', () => {
    expect(getParts('', [{ start: 0, end: 3 }])).toEqual([])
  })

  it('marks a run at the start, in the middle and at the end', () => {
    expect(getParts('abcdef', [{ start: 0, end: 2 }])).toEqual([
      { text: 'ab', isHit: true },
      { text: 'cdef', isHit: false },
    ])
    expect(getParts('abcdef', [{ start: 2, end: 4 }])).toEqual([
      { text: 'ab', isHit: false },
      { text: 'cd', isHit: true },
      { text: 'ef', isHit: false },
    ])
    expect(getParts('abcdef', [{ start: 4, end: 6 }])).toEqual([
      { text: 'abcd', isHit: false },
      { text: 'ef', isHit: true },
    ])
  })

  it('marks the whole line as one run when the whole line is why', () => {
    expect(getParts('abc', [{ start: 0, end: 3 }])).toEqual([{ text: 'abc', isHit: true }])
  })

  it('draws two runs that do not touch as two', () => {
    expect(
      getParts('abcdef', [
        { start: 0, end: 1 },
        { start: 4, end: 5 },
      ]),
    ).toEqual([
      { text: 'a', isHit: true },
      { text: 'bcd', isHit: false },
      { text: 'e', isHit: true },
      { text: 'f', isHit: false },
    ])
  })

  it('reads the runs in whatever order they arrive', () => {
    expect(
      getParts('abcdef', [
        { start: 4, end: 5 },
        { start: 0, end: 1 },
      ]),
    ).toEqual([
      { text: 'a', isHit: true },
      { text: 'bcd', isHit: false },
      { text: 'e', isHit: true },
      { text: 'f', isHit: false },
    ])
  })

  it('folds runs that overlap or touch into one', () => {
    expect(
      getParts('abcdef', [
        { start: 0, end: 3 },
        { start: 2, end: 4 },
      ]),
    ).toEqual([
      { text: 'abcd', isHit: true },
      { text: 'ef', isHit: false },
    ])
    expect(
      getParts('abcdef', [
        { start: 0, end: 2 },
        { start: 2, end: 4 },
      ]),
    ).toEqual([
      { text: 'abcd', isHit: true },
      { text: 'ef', isHit: false },
    ])
  })

  it('reads a run given back to front', () => {
    expect(getParts('abcdef', [{ start: 4, end: 2 }])).toEqual([
      { text: 'ab', isHit: false },
      { text: 'cd', isHit: true },
      { text: 'ef', isHit: false },
    ])
  })

  it('brings a run that runs off either end back inside the line', () => {
    expect(getParts('abc', [{ start: -5, end: 99 }])).toEqual([{ text: 'abc', isHit: true }])
  })

  it('drops a run with nothing in it', () => {
    expect(getParts('abc', [{ start: 1, end: 1 }])).toEqual([{ text: 'abc', isHit: false }])
  })

  it('never ends a run on half a character', () => {
    // The emoji is two code units, and the run names one of them.
    const text = 'a👋b'
    expect(getParts(text, [{ start: 1, end: 2 }])).toEqual([
      { text: 'a', isHit: false },
      { text: '👋', isHit: true },
      { text: 'b', isHit: false },
    ])
    expect(getParts(text, [{ start: 2, end: 3 }])).toEqual([
      { text: 'a', isHit: false },
      { text: '👋', isHit: true },
      { text: 'b', isHit: false },
    ])
  })
})

describe('where the half of a pair is moved off', () => {
  const HIGH_START = '\ud800'
  const HIGH_END = '\udbff'
  const LOW_START = '\udc00'
  const LOW_END = '\udfff'

  /** The run a span on the second unit of `first` + `second` picks out, in `x...y`. */
  const picked = (first: string, second: string) =>
    getParts(`x${first}${second}y`, [{ start: 2, end: 3 }])

  it('moves outwards from the middle of a pair at either end of the surrogate ranges', () => {
    for (const [first, second] of [
      [HIGH_START, LOW_START],
      [HIGH_END, LOW_END],
      [HIGH_START, LOW_END],
      [HIGH_END, LOW_START],
    ] as const) {
      expect(picked(first, second)).toEqual([
        { text: 'x', isHit: false },
        { text: first + second, isHit: true },
        { text: 'y', isHit: false },
      ])
    }
  })

  it('leaves a span alone when the unit before it does not open a pair', () => {
    for (const first of ['\ud7ff', LOW_START, 'a']) {
      expect(picked(first, LOW_START)).toEqual([
        { text: `x${first}`, isHit: false },
        { text: LOW_START, isHit: true },
        { text: 'y', isHit: false },
      ])
    }
  })

  it('leaves a span alone when the unit it starts on does not close a pair', () => {
    for (const second of [HIGH_END, '\ue000', 'b']) {
      expect(picked(HIGH_START, second)).toEqual([
        { text: `x${HIGH_START}`, isHit: false },
        { text: second, isHit: true },
        { text: 'y', isHit: false },
      ])
    }
  })
})
