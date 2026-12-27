import { describe, expect, it } from 'vitest'

import { canStart, getLearnedShare, getSpentShare, hasNothingToBegin, isSpent } from './progress'
import { CLOSES_NOTHING } from './types'
import type { Preset } from './types'
import type { BudgetKeys, DeckCardsDue } from './vault/types'

const deck = (fields: Partial<DeckCardsDue> = {}): DeckCardsDue => ({
  deck: 'decks/Words.md',
  reviewCards: 20,
  due: 0,
  new: 0,
  learned: 0,
  unbegun: 20,
  ...fields,
})

const preset = (fields: Partial<Preset> = {}): Preset => ({
  path: 'Sanskrit.md',
  name: 'Sanskrit',
  settings: null,
  decks: ['decks/Words.md'],
  named: 1,
  reviewCards: 20,
  cards: 0,
  budget: { new: 0, reviews: 45, minutes: 20 },
  closes: { new: '', reviews: '', minutes: 'minutes_a_day' },
  reviewed: 0,
  reviewedNew: 0,
  reviewedReviews: 0,
  took: 0,
  paused: '',
  wrong: '',
  ...fields,
})

describe('whether a deck holds nothing that can ever be requested for', () => {
  it('holds nothing where every review card is unbegun and its preset begins none a day', () => {
    expect(hasNothingToBegin(deck(), preset())).toBe(true)
  })

  it('holds something where its preset begins cards', () => {
    expect(
      hasNothingToBegin(deck(), preset({ budget: { new: 5, reviews: 45, minutes: 20 } })),
    ).toBe(false)
  })

  it('holds something where some of its cards have been begun', () => {
    expect(hasNothingToBegin(deck({ unbegun: 19 }), preset())).toBe(false)
  })

  it('is no such deck where it holds no review cards at all', () => {
    expect(hasNothingToBegin(deck({ reviewCards: 0, unbegun: 0 }), preset())).toBe(false)
  })

  it('is no such deck where nothing says which preset schedules it', () => {
    expect(hasNothingToBegin(deck(), undefined)).toBe(false)
  })
})

describe('how far through its day a preset remains against a budget of nothing', () => {
  it('remains at nothing, however much was answered', () => {
    const one = preset({
      budget: { new: 0, reviews: 0, minutes: 0 },
      closes: { new: 'new_a_day', reviews: 'reviews_a_day', minutes: 'minutes_a_day' },
      reviewed: 7,
      reviewedNew: 3,
      reviewedReviews: 4,
      took: 5,
    })

    expect(getSpentShare(one)).toBe(0)
  })

  it('remains at nothing where nothing was answered either', () => {
    const one = preset({
      budget: { new: 0, reviews: 0, minutes: 0 },
      closes: { new: 'new_a_day', reviews: 'reviews_a_day', minutes: 'minutes_a_day' },
    })

    expect(getSpentShare(one)).toBe(0)
  })
})

/** A preset steered by how long its day runs, which is the ordinary one. */
const byMinutes: BudgetKeys = { new: '', reviews: '', minutes: 'minutes_a_day' }

/** A preset steered by counts of cards, where the counts close the day. */
const byCounts: BudgetKeys = { new: 'new_a_day', reviews: 'reviews_a_day', minutes: '' }

// A budget the goal does not name keeps its configured value and does not bind.
// Weighing the day against such a budget would measure against a limit that does
// not apply.
describe('how far through its day a preset remains', () => {
  // The user's defaults keep ten new cards a day while being steered by twenty
  // minutes, which is nearer sixty cards. Ten was never a wall.
  it('is weighed against the minutes alone where the minutes close the day', () => {
    const one = preset({
      budget: { new: 10, reviews: 0, minutes: 20 },
      closes: byMinutes,
      reviewed: 30,
      took: 5,
    })

    expect(getSpentShare(one)).toBeCloseTo(0.25)
    expect(isSpent(one)).toBe(false)
  })

  it('is weighed against the counts where the counts are what close it', () => {
    const one = preset({
      budget: { new: 10, reviews: 45, minutes: 20 },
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
      budget: { new: 10, reviews: 200, minutes: 20 },
      closes: byCounts,
      reviewed: 10,
      reviewedNew: 10,
      reviewedReviews: 0,
      took: 4,
    })

    expect(getSpentShare(one)).toBeCloseTo(1)
    expect(isSpent(one)).toBe(true)
  })

  it('remains at the reviews where they are the fuller of the two', () => {
    const one = preset({
      budget: { new: 10, reviews: 200, minutes: 20 },
      closes: byCounts,
      reviewed: 152,
      reviewedNew: 2,
      reviewedReviews: 150,
    })

    expect(getSpentShare(one)).toBeCloseTo(0.75)
  })

  // A goal of a date paces the new cards and leaves the reviews unbounded, so
  // the reviews close nothing and are weighed against nothing.
  it('leaves a day of reviews under a paced count inside its budget', () => {
    const one = preset({
      budget: { new: 10, reviews: 0, minutes: 0 },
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
      budget: { new: 10, reviews: 45, minutes: 20 },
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

// The row of a deck and the letter drawn on it are one act, and both ask this.
describe('whether starting a session on a deck is offered', () => {
  const createPresets = (one?: Preset) => new Map(one ? [['decks/Words.md', one]] : [])

  it('is offered where the deck has cards due and its preset schedules something', () => {
    expect(canStart(deck({ due: 3 }), createPresets(preset()))).toBe(true)
    expect(canStart(deck({ due: 0, new: 1 }), createPresets(preset()))).toBe(true)
  })

  it('fails where the deck has no cards due', () => {
    expect(canStart(deck({ due: 0 }), createPresets(preset()))).toBe(false)
  })

  it('fails where the preset scheduling it schedules nothing', () => {
    expect(canStart(deck({ due: 3 }), createPresets(preset({ paused: 'no cards per day' })))).toBe(
      false,
    )
  })

  it('is offered where nothing says which preset schedules the deck', () => {
    expect(canStart(deck({ due: 3 }), createPresets())).toBe(true)
  })
})

describe('a deck as a share of itself', () => {
  it('is what remains learned over what the deck holds', () => {
    expect(getLearnedShare(deck({ reviewCards: 20, learned: 5 }))).toBe(0.25)
    expect(getLearnedShare(deck({ reviewCards: 4, learned: 4 }))).toBe(1)
    expect(getLearnedShare(deck({ reviewCards: 4, learned: 0 }))).toBe(0)
  })

  it('is nothing at all for a deck holding no review card', () => {
    expect(getLearnedShare(deck({ reviewCards: 0, learned: 0 }))).toBeNull()
  })
})
