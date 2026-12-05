import { describe, expect, it } from 'vitest'
import { StopReason } from '../../lib/stop'
import { DEFAULT_SETTINGS, formatSettings } from '../../lib/wire/settings'
import type { SettingsMessage } from '../../lib/wire/settings'
import type { PresetsClient } from '../api/presets'
import { canStart, getSpentShare, isSpent } from '../lib/progress'
import { CLOSES_NOTHING } from '../lib/types'
import type { Budget, Preset, Settings } from '../lib/types'
import { getGoalWords, getLeftWords, getStoppedWords, STOPPED } from '../lib/words'
import type { BudgetKeys } from '../lib/vault/types'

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

const createSettingsMessage = (one: Settings): SettingsMessage =>
  formatSettings({ ...DEFAULT_SETTINGS, ...one })

const budget = (fields: Partial<Budget> = {}): Budget => ({
  new: 10,
  reviews: 200,
  minutes: 20,
  ...fields,
})

/** A preset steered by how long its day runs, which is the ordinary one. */
const byMinutes: BudgetKeys = { new: '', reviews: '', minutes: 'minutes_a_day' }

/** A preset steered by counts of cards, where the counts close the day. */
const byCounts: BudgetKeys = { new: 'new_a_day', reviews: 'reviews_a_day', minutes: '' }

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

const createPresets = (
  by: Record<string, { path: string; title: string; settings: Settings; stopsOn?: StopReason }>,
): PresetsClient => ({
  async getVaultDeckPreset({ deck }) {
    const one = by[deck]
    if (!one) return {}
    return {
      preset: {
        path: one.path,
        title: one.title,
        settings: createSettingsMessage(one.settings),
        problems: [],
        stopsOn: one.stopsOn ?? StopReason.NOTHING,
      },
    }
  },
})

// Why a preset schedules nothing is the core's verdict, rendered here in words.
// Two of the reasons name a day: the day the goal targets, which the settings
// carry, and the current day of the week.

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

// A budget the goal does not name keeps its configured value and does not bind.
// Weighing the day against such a budget would measure against a limit that does
// not apply.
describe('how far through its day a preset remains', () => {
  // The user's defaults keep ten new cards a day while being steered by twenty
  // minutes, which is nearer sixty cards. Ten was never a wall.
  it('is weighed against the minutes alone where the minutes close the day', () => {
    const one = preset({
      budget: budget({ new: 10, reviews: 0, minutes: 20 }),
      closes: byMinutes,
      reviewed: 30,
      took: 5,
    })

    expect(getSpentShare(one)).toBeCloseTo(0.25)
    expect(isSpent(one)).toBe(false)
  })

  it('is weighed against the counts where the counts are what close it', () => {
    const one = preset({
      budget: budget({ new: 10, reviews: 45, minutes: 20 }),
      closes: byCounts,
      reviewed: 11,
      reviewedNew: 2,
      reviewedReviews: 9,
      took: 40,
    })

    expect(getSpentShare(one)).toBeCloseTo(0.2)
  })

  // Two budgets that close one day both limit it, and the day's progress is that of
  // the budget reached first. Answering every new card the day holds exhausts the
  // day on that side.
  it('remains at the fuller of two counts and not at their sum', () => {
    const one = preset({
      budget: budget({ new: 10, reviews: 200, minutes: 20 }),
      closes: byCounts,
      reviewed: 10,
      reviewedNew: 10,
      reviewedReviews: 0,
      took: 4,
    })

    expect(getSpentShare(one)).toBeCloseTo(1)
    expect(isSpent(one)).toBe(true)
  })

  // A goal of a date paces the new cards and leaves the reviews unbounded, so
  // the reviews close nothing and are weighed against nothing.
  it('leaves a day of reviews under a paced count inside its budget', () => {
    const one = preset({
      budget: budget({ new: 10, reviews: 0, minutes: 0 }),
      closes: { new: 'by_date', reviews: '', minutes: '' },
      reviewed: 50,
      reviewedNew: 10,
      reviewedReviews: 40,
      took: 30,
    })

    expect(getSpentShare(one)).toBeCloseTo(1)
  })

  it('keeps the fuller of them where both close the day', () => {
    const one = preset({
      budget: budget({ new: 10, reviews: 45, minutes: 20 }),
      closes: { new: 'new_a_day', reviews: 'reviews_a_day', minutes: 'minutes_a_day' },
      reviewed: 11,
      took: 15,
    })

    expect(getSpentShare(one)).toBeCloseTo(0.75)
  })

  it('remains at nothing where no budget closes the day at all', () => {
    expect(getSpentShare(preset({ closes: CLOSES_NOTHING, reviewed: 30, took: 40 }))).toBe(0)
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

// The row of a deck and the letter drawn on it are one act, and both ask this.
describe('whether starting a session on a deck is offered', () => {
  const deck = (due: number, fresh = 0) => ({
    deck: 'decks/Words.md',
    reviewCards: 20,
    due,
    new: fresh,
    learned: 0,
    unbegun: 0,
  })
  const createPresets = (one?: Preset) => new Map(one ? [['decks/Words.md', one]] : [])

  it('is offered where the deck has cards due and its preset schedules something', () => {
    expect(canStart(deck(3), createPresets(preset()))).toBe(true)
    expect(canStart(deck(0, 1), createPresets(preset()))).toBe(true)
  })

  it('fails where the deck has no cards due', () => {
    expect(canStart(deck(0), createPresets(preset()))).toBe(false)
  })

  it('fails where the preset scheduling it schedules nothing', () => {
    expect(canStart(deck(3), createPresets(preset({ paused: 'no cards per day' })))).toBe(false)
  })

  it('is offered where nothing says which preset schedules the deck', () => {
    expect(canStart(deck(3), createPresets())).toBe(true)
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
