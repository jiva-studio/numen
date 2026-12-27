import { describe, expect, it } from 'vitest'
import { StopReason } from '../../lib/stop'
import type { Budget, Preset, Settings } from './types'
import { getGoalWords, getLeftWords, getStoppedWords, STOPPED } from './words'
import type { BudgetKeys } from './vault/types'

const settings = (fields: Partial<Settings> = {}): Settings => ({
  goal: 'minutes',
  byDate: '',
  minutesADay: 20,
  newADay: 10,
  reviewsADay: 200,
  retention: 0.9,
  load: {},
  hasEvenLoad: true,
  ...fields,
})

const budget = (fields: Partial<Budget> = {}): Budget => ({
  new: 10,
  reviews: 200,
  minutes: 20,
  ...fields,
})

/** A preset steered by how long its day runs, which is the ordinary one. */
const byMinutes: BudgetKeys = { new: '', reviews: '', minutes: 'minutes_a_day' }

const preset = (fields: Partial<Preset> = {}): Preset => ({
  path: 'Sanskrit.md',
  name: 'Sanskrit',
  settings: settings(),
  decks: ['decks/Words.md'],
  named: 1,
  reviewCards: 30,
  cards: 30,
  budget: budget(),
  closes: byMinutes,
  reviewed: 0,
  reviewedNew: 0,
  reviewedReviews: 0,
  took: 0,
  paused: '',
  wrong: '',
  ...fields,
})

describe('why a preset schedules nothing, in words', () => {
  const on = '2026-09-05'

  it('says nothing at all of a preset that schedules', () => {
    expect(getStoppedWords(StopReason.NOTHING, settings(), on)).toBe('')
    // A build that reports nothing is read as scheduling.
    expect(getStoppedWords(StopReason.UNSPECIFIED, settings(), on)).toBe('')
  })

  it('says which budget remains at nothing', () => {
    expect(getStoppedWords(StopReason.NO_MINUTES, settings(), on)).toBe('no time budget')
    expect(getStoppedWords(StopReason.NO_CARDS, settings(), on)).toBe('no cards per day')
    expect(getStoppedWords(StopReason.NO_DAY, settings(), on)).toBe('no target date')
  })

  it('names the day a goal aimed at, where the settings carry one', () => {
    const datePreset = settings({ goal: 'date', byDate: '2026-08-31' })

    expect(getStoppedWords(StopReason.PAST_DAY, datePreset, on)).toMatch(
      /^target date August.*passed$/,
    )
    // A preset counted without settings still reports what stopped it.
    expect(getStoppedWords(StopReason.PAST_DAY, null, on)).toBe('target date passed')
  })

  // The fifth of September in 2026 is a Saturday.
  it('names the day of the week carrying none of the load', () => {
    expect(getStoppedWords(StopReason.NO_LOAD, settings(), on)).toBe('no load on Saturday')
  })

  // A week at nothing names no day: there is no next one to name.
  it('names no day for a week carrying none of the load', () => {
    expect(getStoppedWords(StopReason.NO_WEEK, settings(), on)).toBe('no load on any day')
    expect(getStoppedWords(StopReason.NO_WEEK, null, on)).toBe('no load on any day')
  })
})

describe('what a goal evaluates to in words', () => {
  it('says how long a day runs', () => {
    expect(getGoalWords(settings({ minutesADay: 20 }), '2026-09-05')).toBe('20 minutes a day')
    expect(getGoalWords(settings({ minutesADay: 1 }), '2026-09-05')).toBe('1 minute a day')
    expect(getGoalWords(settings({ minutesADay: 0 }), '2026-09-05')).toBe('no time budget')
  })

  it('says the share requested of memory in hundredths', () => {
    expect(getGoalWords(settings({ goal: 'retention', retention: 0.9 }), '2026-09-05')).toBe(
      '90% remembered',
    )
    expect(getGoalWords(settings({ goal: 'retention', retention: 0.85 }), '2026-09-05')).toBe(
      '85% remembered',
    )
  })

  it('says the day, and how far off it is', () => {
    const transcriptText = getGoalWords(
      settings({ goal: 'date', byDate: '2026-09-30' }),
      '2026-09-12',
    )
    expect(transcriptText).toMatch(/^18 days to /)
  })

  it('says no day while the goal names none', () => {
    expect(getGoalWords(settings({ goal: 'date', byDate: '' }), '2026-09-12')).toBe(
      'no target date',
    )
  })

  it('says only the day once it is today or has passed', () => {
    const transcriptText = (byDate: string) =>
      getGoalWords(settings({ goal: 'date', byDate }), '2026-09-12')
    expect(transcriptText('2026-09-12')).toMatch(/^by \S/)
    expect(transcriptText('2026-09-10')).toMatch(/^by \S/)
    expect(transcriptText('2026-09-13')).toMatch(/^1 day to /)
  })
})

describe('what starting a session on a preset would ask', () => {
  // The count is what a session will present, so it is printed as is, under every
  // goal.
  it('is the count itself, whatever budget the preset keeps', () => {
    expect(getLeftWords(preset({ cards: 34 }))).toBe('34 cards')
    expect(getLeftWords(preset({ cards: 34, budget: budget({ minutes: 0 }) }))).toBe('34 cards')
    expect(getLeftWords(preset({ cards: 1 }))).toBe('1 card')
  })

  // A tile with nothing to offer states the reason, as the deck rows below it do.
  it('says the day is full where the budget is what left it nothing', () => {
    expect(getLeftWords(preset({ cards: 0, reviewed: 55, took: 20 }))).toBe('daily limit reached')
  })

  it('says nothing fell due where the day retained none of its cards', () => {
    expect(getLeftWords(preset({ cards: 0, reviewed: 0, took: 0 }))).toBe('nothing due today')
  })
})

// The reasons stand in one column, under a tile and along a deck row, so they
// read in one voice.
describe('why a preset or a deck is asking nothing', () => {
  const on = '2026-09-05'

  it('is returned in one register: a clause in lower case, and never a sentence', () => {
    const response = [
      STOPPED.nothing,
      STOPPED.full,
      getStoppedWords(StopReason.NO_CARDS, null, on),
      getStoppedWords(StopReason.NO_MINUTES, null, on),
    ]

    for (const one of response) {
      expect(one).toBe(one.toLowerCase())
      expect(one).not.toMatch(/[.!?]$/)
    }
    // A day and a day of the week are names, and carry the only capital in one.
    expect(getStoppedWords(StopReason.PAST_DAY, settings({ byDate: '2026-09-30' }), on)).toMatch(
      / passed$/,
    )
    expect(getStoppedWords(StopReason.NO_LOAD, null, on)).toMatch(/^no load on \S+$/)
  })
})
