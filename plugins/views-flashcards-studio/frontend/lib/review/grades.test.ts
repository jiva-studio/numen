import { describe, expect, it } from 'vitest'

import { Rating } from '../wire/review'

import { RATING_BY_GRADE } from './grades'

describe('the four answers', () => {
  // The recorded rating is the grade the user selected. Nothing downstream can
  // distinguish one rating from another, so a swapped pair here schedules a
  // forgotten card a week ahead.
  it('are written down as the four they name', () => {
    expect(RATING_BY_GRADE.again).toBe(Rating.AGAIN)
    expect(RATING_BY_GRADE.hard).toBe(Rating.HARD)
    expect(RATING_BY_GRADE.good).toBe(Rating.GOOD)
    expect(RATING_BY_GRADE.easy).toBe(Rating.EASY)
  })
})
