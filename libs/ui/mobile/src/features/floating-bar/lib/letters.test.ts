import { describe, expect, it } from 'vitest'
import { scheduleLetters, splitLetters } from './letters'

const NEW = Infinity
const getSteps = (times: readonly number[]) =>
  times.slice(1).map((time, index) => time - (times[index] ?? 0))

describe('the letters of a word', () => {
  it('are what a person sees as one letter', () => {
    expect(splitLetters('né👩‍🌾!')).toEqual(['n', 'é', '👩‍🌾', '!'])
  })
})

describe('the times at which letters start', () => {
  it('begin at once and go on in even steps', () => {
    expect(scheduleLetters([NEW, NEW, NEW], -Infinity, 1000)).toEqual([1000, 1060, 1120])
  })

  it('go on one step after the last letter that has started', () => {
    expect(scheduleLetters([NEW, NEW], 990, 1000)).toEqual([1050, 1110])
  })

  it('queue new letters behind those that wait', () => {
    expect(scheduleLetters([1020, 1080, NEW, NEW], 960, 1000)).toEqual([1020, 1080, 1140, 1200])
  })

  it('come closer together so that the last letter starts within the longest wait', () => {
    const times = scheduleLetters(Array<number>(100).fill(NEW), -Infinity, 1000)
    expect(times.at(-1)).toBeCloseTo(1600, 0)
    const steps = getSteps(times)
    expect(Math.max(...steps) - Math.min(...steps)).toBeLessThan(0.1)
  })

  it('never delay a letter that waits', () => {
    const waiting = Array.from({ length: 50 }, (_, index) => 1000 + (index + 1) * 6)
    const times = scheduleLetters([...waiting, NEW], 1000, 1000)
    waiting.forEach((planned, index) => expect(times[index]).toBeLessThanOrEqual(planned))
    expect(times[50]).toBeGreaterThan(times[49]!)
  })
})
