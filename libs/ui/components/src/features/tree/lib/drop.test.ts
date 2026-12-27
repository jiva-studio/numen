import { describe, expect, it } from 'vitest'
import { findHolder, getRowDropTarget, isRefused } from './drop'
import type { RowId } from './row'
import { getShownRows, WORK_ROWS as ROWS } from '../fixtures/rows'

describe('where a drag lands', () => {
  // work, plans, pages, empty, loose — one row every 24.
  const visibleRows = getShownRows('work')
  const HEIGHT = 24
  const getDropTargetAt = (y: number, ...dragging: readonly RowId[]) =>
    getRowDropTarget(visibleRows, dragging.length ? dragging : ['friday'], { y, height: HEIGHT })

  it('goes into a row that holds, over the middle of it', () => {
    expect(getDropTargetAt(12)).toStrictEqual({ into: 'work' })
  })

  it('goes between, at either end of a row', () => {
    expect(getDropTargetAt(2)).toStrictEqual({ before: 'work' })
    expect(getDropTargetAt(20)).toStrictEqual({ before: 'plans' })
  })

  it('has no middle over a row that cannot hold', () => {
    expect(getDropTargetAt(52)).toStrictEqual({ before: 'pages' })
    expect(getDropTargetAt(60)).toStrictEqual({ before: 'empty' })
    expect(getDropTargetAt(71)).toStrictEqual({ before: 'empty' })
  })

  it('lands at the top level past the last row, which is the tree’s own area', () => {
    expect(getDropTargetAt(118)).toStrictEqual({ into: null })
    expect(getDropTargetAt(200)).toStrictEqual({ into: null })
  })

  it('lands at the top level under the last row, where nothing arrives after it', () => {
    expect(getDropTargetAt(112)).toStrictEqual({ into: null })
  })

  it('has no drop target above the first row', () => {
    expect(getDropTargetAt(-4)).toBeNull()
  })

  it('lands before the first row at its very top', () => {
    expect(getDropTargetAt(0)).toStrictEqual({ before: 'work' })
  })

  it('has no drop target while the rows have no height', () => {
    expect(getRowDropTarget(visibleRows, ['friday'], { y: 12, height: 0 })).toBeNull()
  })

  it('has no drop target where it would name a row being dragged', () => {
    expect(getDropTargetAt(12, 'work')).toBeNull()
    expect(getDropTargetAt(20, 'plans')).toBeNull()
  })

  it('has no drop target where it would name any of several being dragged', () => {
    expect(getDropTargetAt(12, 'pages', 'work')).toBeNull()
    expect(getDropTargetAt(20, 'loose', 'plans')).toBeNull()
  })
})

describe('the row a drop target puts what is retained inside', () => {
  const visibleRows = getShownRows('work')

  it('is the row itself, going into one', () => {
    expect(findHolder(visibleRows, { into: 'work' })).toBe('work')
  })

  it('is what holds the row it arrives before', () => {
    expect(findHolder(visibleRows, { before: 'pages' })).toBe('work')
  })

  it('is nothing at the top level', () => {
    expect(findHolder(visibleRows, { before: 'empty' })).toBeNull()
    expect(findHolder(visibleRows, { before: 'gone' })).toBeNull()
  })
})

describe('what rows being dragged are rejected', () => {
  it('is one of themselves', () => {
    expect(isRefused(ROWS, ['work'], 'work')).toBe(true)
    expect(isRefused(ROWS, ['loose', 'work'], 'work')).toBe(true)
  })

  it('is anything one of them holds, however deep', () => {
    expect(isRefused(ROWS, ['work'], 'plans')).toBe(true)
    expect(isRefused(ROWS, ['work'], 'friday')).toBe(true)
    expect(isRefused(ROWS, ['loose', 'work'], 'friday')).toBe(true)
  })

  it('is nothing that holds one of them', () => {
    expect(isRefused(ROWS, ['plans'], 'work')).toBe(false)
  })

  it('is nothing alongside them', () => {
    expect(isRefused(ROWS, ['work'], 'empty')).toBe(false)
    expect(isRefused(ROWS, ['loose'], 'friday')).toBe(false)
    expect(isRefused(ROWS, ['empty'], 'plans')).toBe(false)
    expect(isRefused(ROWS, ['pages', 'loose'], 'empty')).toBe(false)
  })

  it('is nothing at the top level', () => {
    expect(isRefused(ROWS, ['work'], null)).toBe(false)
  })

  it('is nothing at all where nothing is being dragged', () => {
    expect(isRefused(ROWS, [], 'work')).toBe(false)
  })
})
