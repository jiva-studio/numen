import { describe, expect, it } from 'vitest'
import {
  GAP,
  getColumnHeight,
  countColumns,
  countFilledColumns,
  findSpreadAt,
  getSpreadStart,
  findFirstMark,
  getLeftInDocument,
  createPages,
  type Flow,
  type Mark,
} from './spread'
import { countAllColumns } from './columnCount'
import { NARROWEST, getColumnWidth } from './columnGrid'
import type { TextRange } from '@numen/ui'

/** A wide reading area, which takes two columns, and a narrow one, which takes one. */
const WIDE = 800
const NARROW = 420

const createFlow = (width: number, columns: number, all: number): Flow => ({
  contentWidth: (all * width) / columns,
  width,
  gap: GAP,
  columns,
})

describe('countColumns', () => {
  it('returns two columns when available width fits minimum column width', () => {
    expect(countColumns(2 * (NARROWEST + GAP), 1)).toBe(2)
    expect(countColumns(2 * (NARROWEST + GAP) - 1, 1)).toBe(1)
  })

  it('returns one column when width is zero', () => {
    expect(countColumns(0, 1)).toBe(1)
  })

  it('accounts for text scale factor', () => {
    const availableWidth = 2 * (NARROWEST + GAP)
    expect(countColumns(availableWidth, 1)).toBe(2)
    expect(countColumns(availableWidth, 1.5)).toBe(1)
  })
})

describe('columnHeight', () => {
  it('fits whole lines within available height', () => {
    expect(getColumnHeight(1000, 24)).toBe(984)
    expect(getColumnHeight(984, 24)).toBe(984)
  })

  it('returns minimum one line height when available height is too short', () => {
    expect(getColumnHeight(20, 24)).toBe(24)
  })

  it('returns total height when line height is zero', () => {
    expect(getColumnHeight(1000, 0)).toBe(1000)
  })

  it('returns zero when area height is zero', () => {
    expect(getColumnHeight(0, 24)).toBe(0)
  })
})

describe('countFilledColumns', () => {
  const flow = { contentWidth: 2 * NARROW + GAP, width: NARROW, gap: GAP, columns: 1 }
  const second = NARROW + GAP

  it('determines filled columns from the furthest mark position', () => {
    expect(countFilledColumns([{ at: 0, x: 0 }], flow)).toBe(1)
    expect(
      countFilledColumns(
        [
          { at: 0, x: 0 },
          { at: 40, x: second },
        ],
        flow,
      ),
    ).toBe(2)
  })

  it('includes marks within rounding tolerance into the corresponding column', () => {
    expect(
      countFilledColumns(
        [
          { at: 0, x: 0 },
          { at: 40, x: second - 0.1875 },
        ],
        flow,
      ),
    ).toBe(2)
    expect(
      countFilledColumns(
        [
          { at: 0, x: 0 },
          { at: 40, x: second + 0.1875 },
        ],
        flow,
      ),
    ).toBe(2)
  })

  it('includes mark placed at column boundary', () => {
    expect(countFilledColumns([{ at: 0, x: NARROW - 1 }], flow)).toBe(1)
  })

  it('returns zero when marks list is empty or width is zero', () => {
    expect(countFilledColumns([], flow)).toBe(0)
    expect(countFilledColumns([{ at: 0, x: 0 }], { ...flow, width: 0 })).toBe(0)
  })
})

describe('getSpreadStart', () => {
  it('computes spread offset as a multiple of column pairs and gaps', () => {
    const flow = createFlow(WIDE, 2, 200)
    const one = getColumnWidth(flow)
    expect(getSpreadStart(flow, 100)).toBe(200 * (one + GAP))
  })

  it('advances starting offset by one container width per spread', () => {
    const flow = createFlow(WIDE, 2, 10)
    expect(getSpreadStart(flow, 1) - getSpreadStart(flow, 0)).toBe(WIDE)
  })
})

describe('inFront', () => {
  const createRuns = (flow: Flow, count: number): Mark[] => {
    const step = getColumnWidth(flow) + GAP
    return Array.from({ length: count }, (_, index) => ({ at: index * 100, x: index * step }))
  }

  it('returns byte offset of first mark in spread', () => {
    const flow = createFlow(WIDE, 2, 10)
    const marks = createRuns(flow, 10)

    expect(findFirstMark(marks, flow, 0)).toBe(0)
    expect(findFirstMark(marks, flow, 1)).toBe(200)
    expect(findFirstMark(marks, flow, 4)).toBe(800)
  })

  it('returns undefined when spread contains no marks', () => {
    const flow = createFlow(WIDE, 2, 10)
    const marks: Mark[] = [
      { at: 0, x: 0 },
      { at: 500, x: getSpreadStart(flow, 3) },
    ]

    expect(findFirstMark(marks, flow, 2)).toBeUndefined()
  })

  it('returns undefined when marks list is empty', () => {
    expect(findFirstMark([], createFlow(WIDE, 2, 1), 0)).toBeUndefined()
  })
})

describe('findSpreadAt', () => {
  const flow = createFlow(WIDE, 2, 10)
  const step = getColumnWidth(flow) + GAP
  const marks: Mark[] = [
    { at: 0, x: 0 },
    { at: 100, x: 3 * step },
    { at: 240, x: 7 * step },
  ]

  it('finds spread index containing or preceding the given byte offset', () => {
    expect(findSpreadAt(marks, flow, 0)).toBe(0)
    expect(findSpreadAt(marks, flow, 99)).toBe(0)
    expect(findSpreadAt(marks, flow, 100)).toBe(1)
    expect(findSpreadAt(marks, flow, 180)).toBe(1)
    expect(findSpreadAt(marks, flow, 240)).toBe(3)
  })

  it('returns spread zero for offsets before the first mark', () => {
    expect(findSpreadAt(marks, flow, -5)).toBe(0)
    expect(findSpreadAt([], flow, 900)).toBe(0)
  })

  it('returns final spread for offsets beyond all marks', () => {
    expect(findSpreadAt(marks, flow, 10_000)).toBe(3)
  })
})

describe('createPages', () => {
  const flow = { contentWidth: 10 * WIDE, width: WIDE, gap: GAP, columns: 2 }
  const document = { start: 2000, end: 3000 }
  const book = { start: 0, end: 10_000 }

  const createMarks = (columns: number): Mark[] =>
    Array.from({ length: columns }, (_, column) => ({
      at: document.start + column,
      x: column * (getColumnWidth(flow) + GAP),
    }))

  const marks = createMarks(countAllColumns(flow))
  const here = marks.length
  const perColumn = (document.end - document.start) / here
  const before = Math.round((document.start - book.start) / perColumn)
  const pages = (b: TextRange, d: TextRange, spread: number, m: readonly Mark[] = marks) =>
    createPages({ book: b, document: d, flow, spread, marks: m })

  it('advances page count by columns rendered per spread', () => {
    const first = pages(book, document, 0)
    const next = pages(book, document, 1)
    expect(next.page - first.page).toBe(2)
  })

  it('calculates page number based on byte distribution', () => {
    expect(pages(book, document, 0).page).toBe(before + 1)
    expect(pages(book, document, 0).pages).toBe(Math.round((book.end - book.start) / perColumn))
  })

  it('counts only columns with actual content', () => {
    const one = createMarks(1)
    expect(countFilledColumns(one, flow)).toBe(1)
    expect(pages({ ...document }, document, 0, one)).toEqual({ page: 1, pages: 1 })
  })

  it('defaults to page 1 of 1 when no marks exist', () => {
    expect(pages(book, document, 0, [])).toEqual({ page: 1, pages: 1 })
  })
})

describe('leftInDocument', () => {
  const flow: Flow = { contentWidth: 2700, width: 800, gap: GAP, columns: 2 }
  const marks: readonly Mark[] = [
    { at: 0, x: 10 },
    { at: 400, x: 1610 },
  ]

  it('returns count of columns remaining after active spread', () => {
    expect(getLeftInDocument(flow, 0, marks)).toBe(3)
  })

  it('returns zero when active spread is the final spread', () => {
    expect(getLeftInDocument(flow, 2, marks)).toBe(0)
  })
})

describe('createPages with byte distribution', () => {
  const flow = { contentWidth: 10 * WIDE, width: WIDE, gap: GAP, columns: 2 }
  const marks: Mark[] = [
    { at: 100, x: 0 },
    { at: 200, x: getColumnWidth(flow) + GAP },
  ]

  it('calculates page count when document has zero bytes', () => {
    const empty = { start: 100, end: 100 }
    expect(
      createPages({ book: { start: 100, end: 5000 }, document: empty, flow, spread: 0, marks }),
    ).toStrictEqual({
      page: 1,
      pages: 2,
    })
  })

  it('clamps active page index to minimum 1', () => {
    const empty = { start: 100, end: 100 }
    expect(
      createPages({ book: { start: 0, end: 1000 }, document: empty, flow, spread: -1, marks }).page,
    ).toBe(1)
  })

  it('ensures total pages covers document end position', () => {
    expect(
      createPages({
        book: { start: 0, end: 550 },
        document: { start: 500, end: 1000 },
        flow,
        spread: 0,
        marks,
      }),
    ).toStrictEqual({
      page: 3,
      pages: 4,
    })
  })
})
