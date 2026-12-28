import { describe, expect, it } from 'vitest'
import { formatCount, formatPercent } from '@numen/ui'
import type { ErrorCode } from '../../types'
import { t } from '../../lib/t'
import {
  formatBuys,
  formatGoalCost,
  formatGoalValue,
  formatKnobValue,
  formatReadError,
  formatWriteError,
  getAxisXName,
  getAxisYName,
  getEmptyGoalExplanation,
  getMarkName,
} from './formatPreset'

const samplePoint = {
  value: 30,
  reviews: 12,
  minutes: 20,
  horizon: 14,
  clears: null as number | null,
  short: 0,
  cards: 40,
}

describe('formatBuys', () => {
  it('says a pile that no projected day clears is not within the horizon', () => {
    const lines = formatBuys('minutes', { ...samplePoint, clears: -1 })
    expect(lines[2]).toBe(`not within ${formatCount(14, 'day')}`)
  })

  it('says a pile cleared on day zero is gone in zero days', () => {
    const lines = formatBuys('minutes', { ...samplePoint, clears: 0 })
    expect(lines[2]).toBe(`overdue gone in ${formatCount(0, 'day')}`)
  })

  it('says nothing about the overdue where nothing is overdue', () => {
    expect(formatBuys('retention', samplePoint)).toEqual([
      `${formatPercent(30)} remembered`,
      `${formatCount(20, 'minute')} a day`,
    ])
  })

  it('names the card count of a session under a goal of minutes', () => {
    expect(formatBuys('minutes', samplePoint)[1]).toBe(`${formatCount(12, 'card')} a session`)
  })

  it('adds the cards no pace reaches under a goal of a date', () => {
    expect(formatBuys('date', { ...samplePoint, short: 3 })).toEqual([
      `${formatCount(30, 'day')} off`,
      `${formatCount(20, 'minute')} a day`,
      '3 of 40 not reachable',
    ])
    expect(formatBuys('date', samplePoint)).toHaveLength(2)
  })
})

describe('the axis units', () => {
  it('names both axes for each goal', () => {
    expect(getAxisYName('minutes')).toBe('Cards in a session')
    expect(getAxisYName('retention')).toBe('Minutes per day')
    expect(getAxisXName('retention')).toBe('Retention')
    expect(getAxisXName('date')).toBe('Days from today')
    expect(getAxisXName('minutes')).toBe('Minutes per day')
  })

  it('reads a height in cards under minutes and in minutes under the other goals', () => {
    expect(formatGoalCost('minutes', 5)).toBe(formatCount(5, 'card'))
    expect(formatGoalCost('date', 5)).toBe('5 min')
  })

  it('reads a width as a share, a day count or minutes', () => {
    expect(formatGoalValue('retention', 0.8)).toBe('80%')
    expect(formatGoalValue('date', 7)).toBe('7 d')
    expect(formatGoalValue('minutes', 7)).toBe('7 min')
  })

  it('names the mark under each goal', () => {
    expect(getMarkName('retention')).toBe('best retention')
    expect(getMarkName('date')).toBe('earliest date')
    expect(getMarkName('minutes')).toBe('enough time')
  })

  it('reads the value in the units of its goal', () => {
    expect(formatKnobValue('retention', 0.9, 'Mon')).toBe('90% remembered')
    expect(formatKnobValue('date', 3, 'Mon')).toBe(`${formatCount(3, 'day')} to Mon`)
    expect(formatKnobValue('minutes', 3, 'Mon')).toBe(`${formatCount(3, 'minute')} a day`)
  })
})

describe('the words of an error', () => {
  const errors: readonly ErrorCode[] = ['notFound', 'tooLarge', 'notANote', 'unreadable']

  it('are a sentence of its own for each error of a read and of a write', () => {
    for (const format of [formatReadError, formatWriteError]) {
      const sentences = errors.map((error) => format(error))
      expect(sentences.every((one) => one !== '')).toBe(true)
      expect(new Set(sentences).size).toBe(errors.length)
    }
  })

  // After a failed write the settings exist only in the tab.
  it('say that the settings are kept where a write failed, and not where a read did', () => {
    for (const error of errors) {
      expect(formatWriteError(error)).toContain('are kept')
      expect(formatReadError(error)).not.toContain('are kept')
    }
  })
})

describe('getEmptyGoalExplanation', () => {
  it('says why the goal has nothing to work on, and nothing where it has', () => {
    expect(getEmptyGoalExplanation('unpointed', 0)).toBe(t('preset.unpointed'))
    expect(getEmptyGoalExplanation('noCards', 4)).toBe(t('preset.noCards', { count: 4 }))
    expect(getEmptyGoalExplanation('beginsNothing', 1)).toBe(t('preset.beginsNothing'))
    expect(getEmptyGoalExplanation('', 1)).toBe('')
  })
})

describe('the explanation of a goal with no cards', () => {
  it('names one deck in the singular and of several by their count', () => {
    expect(t('preset.noCards', { count: 1 })).toBe('The deck using this preset has no cards.')
    expect(t('preset.noCards', { count: 3 })).toBe('The 3 decks using this preset have no cards.')
  })
})
