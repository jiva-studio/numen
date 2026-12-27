import { describe, expect, it } from 'vitest'
import { formatCount, formatPercent } from '@numen/ui'
import type { ErrorCode } from '../../types'
import { getEmptyGoalExplanation, WORDS } from './words'

const samplePoint = {
  value: 30,
  reviews: 12,
  minutes: 20,
  horizon: 14,
  clears: null as number | null,
  short: 0,
  cards: 40,
}

describe('WORDS.buys', () => {
  it('says a pile that no projected day clears is not within the horizon', () => {
    const lines = WORDS.buys('minutes', { ...samplePoint, clears: -1 })
    expect(lines[2]).toBe(`not within ${formatCount(14, 'day')}`)
  })

  it('says a pile cleared on day zero is gone in zero days', () => {
    const lines = WORDS.buys('minutes', { ...samplePoint, clears: 0 })
    expect(lines[2]).toBe(`overdue gone in ${formatCount(0, 'day')}`)
  })

  it('says nothing about the overdue where nothing is overdue', () => {
    expect(WORDS.buys('retention', samplePoint)).toEqual([
      `${formatPercent(30)} remembered`,
      `${formatCount(20, 'minute')} a day`,
    ])
  })

  it('names the card count of a session under a goal of minutes', () => {
    expect(WORDS.buys('minutes', samplePoint)[1]).toBe(`${formatCount(12, 'card')} a session`)
  })

  it('adds the cards no pace reaches under a goal of a date', () => {
    expect(WORDS.buys('date', { ...samplePoint, short: 3 })).toEqual([
      `${formatCount(30, 'day')} off`,
      `${formatCount(20, 'minute')} a day`,
      '3 of 40 not reachable',
    ])
    expect(WORDS.buys('date', samplePoint)).toHaveLength(2)
  })
})

describe('WORDS axis units', () => {
  it('names both axes for each goal', () => {
    expect(WORDS.axisY('minutes')).toBe('Cards in a session')
    expect(WORDS.axisY('retention')).toBe('Minutes per day')
    expect(WORDS.axisX('retention')).toBe('Retention')
    expect(WORDS.axisX('date')).toBe('Days from today')
    expect(WORDS.axisX('minutes')).toBe('Minutes per day')
  })

  it('reads a height in cards under minutes and in minutes under the other goals', () => {
    expect(WORDS.formatGoalCost('minutes', 5)).toBe(formatCount(5, 'card'))
    expect(WORDS.formatGoalCost('date', 5)).toBe('5 min')
  })

  it('reads a width as a share, a day count or minutes', () => {
    expect(WORDS.formatGoalValue('retention', 0.8)).toBe('80%')
    expect(WORDS.formatGoalValue('date', 7)).toBe('7 d')
    expect(WORDS.formatGoalValue('minutes', 7)).toBe('7 min')
  })

  it('names the mark under each goal', () => {
    expect(WORDS.markName('retention')).toBe('best retention')
    expect(WORDS.markName('date')).toBe('earliest date')
    expect(WORDS.markName('minutes')).toBe('enough time')
  })

  it('reads the value in the units of its goal', () => {
    expect(WORDS.value('retention', 0.9, 'Mon')).toBe('90% remembered')
    expect(WORDS.value('date', 3, 'Mon')).toBe(`${formatCount(3, 'day')} to Mon`)
    expect(WORDS.value('minutes', 3, 'Mon')).toBe(`${formatCount(3, 'minute')} a day`)
  })
})

describe('the words of an error', () => {
  const errors: readonly ErrorCode[] = ['notFound', 'tooLarge', 'notANote', 'unreadable']

  it('are a sentence of its own for each error of a read and of a write', () => {
    for (const format of [WORDS.notRead, WORDS.notSaved]) {
      const sentences = errors.map((error) => format(error))
      expect(sentences.every((one) => one !== '')).toBe(true)
      expect(new Set(sentences).size).toBe(errors.length)
    }
  })

  // After a failed write the settings exist only in the tab.
  it('say that the settings are kept where a write failed, and not where a read did', () => {
    for (const error of errors) {
      expect(WORDS.notSaved(error)).toContain('are kept')
      expect(WORDS.notRead(error)).not.toContain('are kept')
    }
  })
})

describe('getEmptyGoalExplanation', () => {
  it('says why the goal has nothing to work on, and nothing where it has', () => {
    expect(getEmptyGoalExplanation('unpointed', 0)).toBe(WORDS.unpointed)
    expect(getEmptyGoalExplanation('noCards', 4)).toBe(WORDS.noCards(4))
    expect(getEmptyGoalExplanation('beginsNothing', 1)).toBe(WORDS.beginsNothing)
    expect(getEmptyGoalExplanation('', 1)).toBe('')
  })
})

describe('WORDS.noCards', () => {
  it('names one deck in the singular and of several by their count', () => {
    expect(WORDS.noCards(1)).toBe('The deck using this preset has no cards.')
    expect(WORDS.noCards(3)).toBe('The 3 decks using this preset have no cards.')
  })
})
