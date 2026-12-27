/**
 * The width a grid is laid out in, and the span of time a grid of that width
 * draws.
 */
import { describe, expect, it } from 'vitest'

import { getStretch, measureGrid } from './grid'
import { getDays } from './heatmap'

describe('the stretch a grid asks about', () => {
  const now = new Date('2026-09-18T12:00:00Z')

  // Whatever width a grid ends up with, the days it draws are within the span
  // requested for the widest width it could have.
  it('holds every day a narrower grid would draw', () => {
    const widest = { width: 1600, cell: 11, gap: 3 }
    const stretch = getStretch(widest, now)

    for (const width of [120, 320, 640, 900, 1600]) {
      const { columns } = measureGrid({ ...widest, width })
      for (const one of getDays(columns, now, new Map())) {
        expect(one.day >= stretch.from && one.day <= stretch.to).toBe(true)
      }
    }
  })

  // It opens on a Monday and ends on a Sunday, because a column is a whole week.
  it('runs from a Monday to a Sunday', () => {
    const { from, to } = getStretch({ width: 640, cell: 11, gap: 3 }, now)
    expect(new Date(`${from}T12:00:00Z`).getUTCDay()).toBe(1)
    expect(new Date(`${to}T12:00:00Z`).getUTCDay()).toBe(0)
  })

  // Columns the span does not cover are empty. The caller passes the width of
  // the page, which bounds the grid.
  it('omits extra days when rendered width exceeds requested span', () => {
    const request = getStretch({ width: 640, cell: 11, gap: 3 }, now)
    const { columns } = measureGrid({ width: 1600, cell: 11, gap: 3 })
    const outside = getDays(columns, now, new Map()).filter(
      (one) => one.day < request.from || one.day > request.to,
    )
    expect(outside.length).toBeGreaterThan(0)
  })

  // A wider grid covers more time, and never less.
  it('grows with the room there is', () => {
    const narrowStretch = getStretch({ width: 200, cell: 11, gap: 3 }, now)
    const wideStretch = getStretch({ width: 1600, cell: 11, gap: 3 }, now)
    expect(wideStretch.from < narrowStretch.from).toBe(true)
    expect(wideStretch.to >= narrowStretch.to).toBe(true)
  })
})

describe('the columns that fit a room', () => {
  const cell = 10
  const gap = 2

  it('keeps the gap it was given where one column fits', () => {
    expect(measureGrid({ width: 15, cell, gap })).toEqual({ columns: 1, cell, gap })
  })

  it('spreads what two columns leave over between them', () => {
    expect(measureGrid({ width: 30, cell, gap })).toEqual({ columns: 2, cell, gap: 10 })
  })

  // A wide window shows more weeks of the year and not the same weeks drawn
  // larger, and a narrow window shows fewer weeks and not a grid centered in empty
  // space.
  it('takes as many columns as the room holds', () => {
    expect(measureGrid({ width: 120, cell, gap }).columns).toBe(10)
    expect(measureGrid({ width: 60, cell, gap }).columns).toBe(5)
    expect(measureGrid({ width: 600, cell, gap }).columns).toBe(50)
  })

  it('draws a cell no larger than it is requested to, whatever the room', () => {
    for (const width of [40, 200, 1000, 4000]) {
      expect(measureGrid({ width, cell: 11, gap: 3 }).cell).toBe(11)
    }
  })

  it('spreads what is left over between the cells, so the grid meets both edges', () => {
    const room = measureGrid({ width: 200, cell: 10, gap: 2 })
    const totalWidth = room.columns * 10 + (room.columns - 1) * room.gap
    expect(totalWidth).toBeCloseTo(200, 5)
    expect(room.gap).toBeGreaterThanOrEqual(2)
  })

  it('holds one column where there is room for none', () => {
    expect(measureGrid({ width: 0, cell: 10, gap: 2 }).columns).toBe(1)
    expect(measureGrid({ width: 4, cell: 10, gap: 2 }).columns).toBe(1)
  })
})

describe('the exact stretch of a grid', () => {
  const cell = 10
  const gap = 2
  // A Friday and a Sunday.
  const friday = new Date('2026-09-18T12:00:00')
  const sunday = new Date('2026-09-20T12:00:00')

  it('is the week of now for one column', () => {
    expect(getStretch({ width: 15, cell, gap }, friday)).toEqual({
      from: '2026-09-14',
      to: '2026-09-20',
    })
  })

  it('ends on the last week of the columns for two', () => {
    expect(getStretch({ width: 30, cell, gap }, friday)).toEqual({
      from: '2026-09-14',
      to: '2026-09-27',
    })
  })

  it('reaches back from four weeks ahead once there are more columns than weeks to come', () => {
    expect(getStretch({ width: 70, cell, gap }, friday)).toEqual({
      from: '2026-09-07',
      to: '2026-10-25',
    })
  })

  it('counts a Sunday as the last day of its own week', () => {
    expect(getStretch({ width: 15, cell, gap }, sunday)).toEqual({
      from: '2026-09-14',
      to: '2026-09-20',
    })
  })
})
