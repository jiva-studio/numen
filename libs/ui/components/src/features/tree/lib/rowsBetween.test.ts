import { describe, expect, it } from 'vitest'
import { getRowsBetween } from './rowsBetween'
import { getShownRows } from '../fixtures/rows'

describe('the rows between two rows', () => {
  const visibleRows = getShownRows('work')

  it('are the ones drawn from the first to the second, both among them', () => {
    expect(getRowsBetween(visibleRows, 'work', 'pages')).toStrictEqual(['work', 'plans', 'pages'])
  })

  it('are the same rows in the same order the other way round', () => {
    expect(getRowsBetween(visibleRows, 'pages', 'work')).toStrictEqual(['work', 'plans', 'pages'])
  })

  it('are the one row where both ends are it', () => {
    expect(getRowsBetween(visibleRows, 'plans', 'plans')).toStrictEqual(['plans'])
  })

  it('span whatever a folder boundary puts between them', () => {
    expect(getRowsBetween(visibleRows, 'plans', 'loose')).toStrictEqual([
      'plans',
      'pages',
      'empty',
      'loose',
    ])
  })

  it('are the row reached alone, measured from a row that is not drawn', () => {
    expect(getRowsBetween(visibleRows, 'friday', 'pages')).toStrictEqual(['pages'])
  })

  it('are none at all where the row reached is not drawn', () => {
    expect(getRowsBetween(visibleRows, 'work', 'friday')).toStrictEqual([])
  })
})

describe('the rows between two rows, one of them not drawn', () => {
  const visibleRows = getShownRows('work')

  it('is none where the row reached is not drawn', () => {
    expect(getRowsBetween(visibleRows, 'work', 'gone')).toStrictEqual([])
    expect(getRowsBetween(visibleRows, 'gone', 'gone')).toStrictEqual([])
  })
})
