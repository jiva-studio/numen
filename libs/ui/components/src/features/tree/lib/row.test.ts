import { describe, expect, it, vi } from 'vitest'
import { flatten, getMarkOf, type RowId, type RowMarker } from './row'
import { getShownRows } from '../fixtures/rows'

const getRowIds = (...open: readonly RowId[]) => getShownRows(...open).map((row) => row.id)

describe('what is drawn', () => {
  it('is the top level while nothing is open', () => {
    expect(getRowIds()).toStrictEqual(['work', 'empty', 'loose'])
  })

  it('is what an open row holds, in its place', () => {
    expect(getRowIds('work')).toStrictEqual(['work', 'plans', 'pages', 'empty', 'loose'])
    expect(getRowIds('work', 'plans')).toStrictEqual([
      'work',
      'plans',
      'friday',
      'pages',
      'empty',
      'loose',
    ])
  })

  it('leaves a row shut whose holder is shut', () => {
    expect(getRowIds('plans')).toStrictEqual(['work', 'empty', 'loose'])
  })

  it('leaves a row that cannot hold shut, named or not', () => {
    expect(getRowIds('loose')).toStrictEqual(['work', 'empty', 'loose'])
    expect(getShownRows('loose')[2]?.isOpen).toBe(false)
  })

  it('counts the level from one, down the levels it walked', () => {
    expect(getShownRows('work', 'plans').map((row) => row.level)).toStrictEqual([1, 2, 3, 2, 1, 1])
  })

  it('says which row holds each, and nothing at the top', () => {
    expect(getShownRows('work').map((row) => row.parent)).toStrictEqual([
      null,
      'work',
      'work',
      null,
      null,
    ])
  })

  it('marks the last of the rows its holder holds', () => {
    expect(getShownRows('work').map((row) => row.isLast)).toStrictEqual([
      false,
      false,
      true,
      false,
      true,
    ])
  })

  it('notifies a row that can hold from one that is holding', () => {
    const [, , , empty] = getShownRows('work')
    expect(empty?.hasChildren).toBe(true)
    expect(empty?.hasRows).toBe(false)
  })

  it('draws nothing from nothing', () => {
    expect(flatten([], new Set())).toStrictEqual([])
  })

  it('notifies a row that is holding', () => {
    expect(getShownRows('work').map((row) => row.hasRows)).toStrictEqual([
      true,
      true,
      false,
      false,
      false,
    ])
  })
})

describe('what a row is marked with', () => {
  const marker = (answer: string | null | undefined): RowMarker => ({
    attribute: 'data-place',
    getAttributeValue: () => answer as string | null,
  })

  it('is the attribute set to what the row is answered with', () => {
    expect(getMarkOf(marker('work'), 'pages')).toStrictEqual({ 'data-place': 'work' })
  })

  it('is the attribute set to an empty answer', () => {
    expect(getMarkOf(marker(''), null)).toStrictEqual({ 'data-place': '' })
  })

  it('is requested about the row it marks', () => {
    const getAttributeValue = vi.fn<(row: RowId | null) => string | null>(() => 'x')
    getMarkOf({ attribute: 'data-place', getAttributeValue }, 'pages')
    expect(getAttributeValue).toHaveBeenCalledWith('pages')
  })

  it('is nothing where the row is answered with null', () => {
    expect(getMarkOf(marker(null), 'pages')).toStrictEqual({})
  })

  it('is nothing where the row is answered with nothing', () => {
    expect(getMarkOf(marker(undefined), 'pages')).toStrictEqual({})
  })

  it('is nothing where there is no marker', () => {
    expect(getMarkOf(undefined, 'pages')).toStrictEqual({})
  })
})
