import { describe, expect, it } from 'vitest'
import type { RowId } from './row'
import { getAllRows, isSameSelection, PLAIN, resolveSelection, type Press } from './select'
import { getShownRows } from '../fixtures/rows'

describe('what a press makes the selection', () => {
  const visibleRows = getShownRows('work')
  const JOINING: Press = { isJoining: true, isExtending: false }
  const REACHING: Press = { isJoining: false, isExtending: true }
  const select = (rows: readonly RowId[], anchor: RowId | null, row: RowId, press = PLAIN) =>
    resolveSelection(visibleRows, { rows, anchor }, { row, press })

  it('is the row alone, pressed plainly', () => {
    expect(select(['plans', 'pages'], 'plans', 'loose')).toStrictEqual({
      rows: ['loose'],
      anchor: 'loose',
    })
  })

  it('takes a row in that remains outside it, joining', () => {
    expect(select(['work'], 'work', 'pages', JOINING)).toStrictEqual({
      rows: ['work', 'pages'],
      anchor: 'pages',
    })
  })

  it('takes a row out that remains in it, joining', () => {
    expect(select(['work', 'pages'], 'work', 'pages', JOINING)).toStrictEqual({
      rows: ['work'],
      anchor: 'pages',
    })
  })

  it('draws what it joined in the order the rows are drawn', () => {
    expect(select(['loose', 'pages'], 'loose', 'work', JOINING).rows).toStrictEqual([
      'work',
      'pages',
      'loose',
    ])
  })

  it('reaches from the anchor to the row, in the order they are drawn', () => {
    expect(select(['plans'], 'plans', 'empty', REACHING)).toStrictEqual({
      rows: ['plans', 'pages', 'empty'],
      anchor: 'plans',
    })
  })

  it('reaches back to the anchor from a row above it', () => {
    expect(select(['pages'], 'pages', 'work', REACHING).rows).toStrictEqual([
      'work',
      'plans',
      'pages',
    ])
  })

  it('leaves the anchor at its current position, reaching again from it', () => {
    const once = select(['work'], 'work', 'pages', REACHING)
    const twice = select(once.rows, once.anchor, 'loose', REACHING)

    expect(twice.anchor).toBe('work')
    expect(twice.rows).toStrictEqual(['work', 'plans', 'pages', 'empty', 'loose'])
  })

  it('reaches from the row itself where there is no anchor yet', () => {
    expect(select([], null, 'pages', REACHING)).toStrictEqual({
      rows: ['pages'],
      anchor: 'pages',
    })
  })

  it('drops a row that is not drawn', () => {
    expect(
      resolveSelection(
        getShownRows(),
        { rows: ['plans'], anchor: 'plans' },
        { row: 'loose', press: JOINING },
      ).rows,
    ).toStrictEqual(['loose'])
  })
})

describe('every row drawn, selected at once', () => {
  it('is all of them, in the order they are drawn', () => {
    expect(getAllRows(getShownRows('work'), 'pages')).toStrictEqual({
      rows: ['work', 'plans', 'pages', 'empty', 'loose'],
      anchor: 'pages',
    })
  })

  it('puts the anchor on the first row where there is none', () => {
    expect(getAllRows(getShownRows(), null).anchor).toBe('work')
  })

  it('is nothing at all where nothing is drawn', () => {
    expect(getAllRows([], null)).toStrictEqual({ rows: [], anchor: null })
  })
})

describe('two selections', () => {
  it('are the same holding the same rows in the same order', () => {
    expect(isSameSelection(['work', 'pages'], ['work', 'pages'])).toBe(true)
    expect(isSameSelection([], [])).toBe(true)
  })

  it('are not the same in another order, or of another length', () => {
    expect(isSameSelection(['work', 'pages'], ['pages', 'work'])).toBe(false)
    expect(isSameSelection(['work'], ['work', 'pages'])).toBe(false)
  })
})
