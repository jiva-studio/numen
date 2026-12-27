import { describe, expect, it } from 'vitest'
import { dragLabel, getDraggedRows } from './drag'
import type { RowId } from './row'
import { getShownRows } from '../fixtures/rows'

describe('the rows a press drags', () => {
  it('are the selection, where the row remains in it', () => {
    expect(getDraggedRows(['work', 'pages'], 'pages')).toStrictEqual(['work', 'pages'])
  })

  it('are the row alone, at its current position outside', () => {
    expect(getDraggedRows(['work', 'pages'], 'loose')).toStrictEqual(['loose'])
    expect(getDraggedRows([], 'loose')).toStrictEqual(['loose'])
  })
})

describe('what follows the pointer', () => {
  const visibleRows = getShownRows('work')
  const point = { x: 40, y: 60 }
  const formatCount = (rows: number) => `${rows} rows`
  const label = (rows: readonly RowId[]) =>
    dragLabel(visibleRows, rows, { at: point, getCountWords: formatCount })

  it('is the name of the one row dragged', () => {
    expect(label(['pages'])).toStrictEqual({ label: 'Pages', at: point })
  })

  it('is how many are dragged, where there are several', () => {
    expect(label(['work', 'pages'])?.label).toBe('2 rows')
  })

  it('is the identity of a row dragged that is not drawn', () => {
    expect(label(['friday'])?.label).toBe('friday')
  })

  it('is nothing at all while nothing is dragged', () => {
    expect(label([])).toBeNull()
  })
})
