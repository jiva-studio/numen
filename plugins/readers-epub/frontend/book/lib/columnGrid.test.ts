import { describe, expect, it } from 'vitest'
import { countAllColumns } from './columnCount'
import { countSpreads, getColumn, getColumnWidth, getSpread } from './columnGrid'
import { GAP, type Flow } from './spread'

/** A wide reading area, which takes two columns, and a narrow one, which takes one. */
const WIDE = 800
const NARROW = 420

const createFlow = (width: number, columns: number, all: number): Flow => ({
  contentWidth: (all * width) / columns,
  width,
  gap: GAP,
  columns,
})

describe('getColumnWidth', () => {
  it('calculates column width subtracting gap', () => {
    expect(getColumnWidth({ contentWidth: 0, width: WIDE, gap: GAP, columns: 2 })).toBe(
      WIDE / 2 - GAP,
    )
    expect(getColumnWidth({ contentWidth: 0, width: NARROW, gap: GAP, columns: 1 })).toBe(
      NARROW - GAP,
    )
  })
})

describe('countSpreads and columnsInAll', () => {
  it('calculates total column count from content width', () => {
    expect(countAllColumns(createFlow(WIDE, 2, 10))).toBe(10)
    expect(countAllColumns(createFlow(NARROW, 1, 7))).toBe(7)
  })

  it('converts columns to spreads based on columns per spread', () => {
    expect(countSpreads(createFlow(WIDE, 2, 10))).toBe(5)
    expect(countSpreads(createFlow(WIDE, 2, 9))).toBe(5)
    expect(countSpreads(createFlow(NARROW, 1, 7))).toBe(7)
  })

  it('does not add extra spread for trailing gaps', () => {
    const flow = createFlow(WIDE, 2, 10)
    expect(countSpreads({ ...flow, contentWidth: flow.contentWidth + GAP })).toBe(5)
  })

  it('does not add extra spread for fractional pixel rounding', () => {
    const flow = createFlow(WIDE, 2, 10)
    expect(countSpreads({ ...flow, contentWidth: flow.contentWidth + 0.5 })).toBe(5)
    expect(countSpreads({ ...flow, contentWidth: flow.contentWidth - 0.5 })).toBe(5)
  })

  it('returns zero for empty content', () => {
    expect(countSpreads({ contentWidth: 0, width: WIDE, gap: GAP, columns: 2 })).toBe(0)
    expect(countAllColumns({ contentWidth: 0, width: WIDE, gap: GAP, columns: 2 })).toBe(0)
  })

  it('returns one spread for single-line content', () => {
    expect(countSpreads(createFlow(WIDE, 2, 1))).toBe(1)
    expect(countSpreads(createFlow(NARROW, 1, 1))).toBe(1)
  })

  it('returns zero when container width is zero', () => {
    expect(countSpreads({ contentWidth: 1000, width: 0, gap: GAP, columns: 1 })).toBe(0)
  })
})

describe('getSpread', () => {
  it('maps horizontal position to the correct spread index', () => {
    const flow = createFlow(WIDE, 2, 10)
    const step = getColumnWidth(flow) + GAP

    expect(getSpread(flow, 0)).toBe(0)
    expect(getSpread(flow, step)).toBe(0)
    expect(getSpread(flow, 2 * step)).toBe(1)
    expect(getSpread(flow, 3 * step)).toBe(1)
    expect(getSpread(flow, 8 * step)).toBe(4)
  })

  it('clamps spread index to the valid range', () => {
    const flow = createFlow(WIDE, 2, 10)
    expect(getSpread(flow, 100_000)).toBe(4)
    expect(getSpread(flow, -100)).toBe(0)
  })
})

describe('zero columns layout', () => {
  it('returns zero column width when columns count is zero', () => {
    expect(getColumnWidth({ contentWidth: 500, width: 800, gap: GAP, columns: 0 })).toBe(0)
  })

  it('evaluates to zero columns and zero spreads when dimensions are zero', () => {
    expect(countAllColumns({ contentWidth: 500, width: 0, gap: GAP, columns: 2 })).toBe(0)
    expect(countSpreads({ contentWidth: 500, width: 800, gap: GAP, columns: 0 })).toBe(0)
  })
})

describe('spread index when gap fills column', () => {
  it('returns spread zero when column width is zero', () => {
    const flow = { contentWidth: 500, width: 100, gap: GAP, columns: 2 }
    expect(getColumnWidth(flow)).toBe(0)
    expect(getSpread(flow, 300)).toBe(0)
  })
})

describe('getColumn with unmeasured dimensions', () => {
  it('returns column index zero', () => {
    const flow = { contentWidth: 500, width: 0, gap: GAP, columns: 2 }
    expect(getColumn(flow, 0)).toBe(0)
    expect(getColumn(flow, 300)).toBe(0)
  })
})
