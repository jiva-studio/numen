import { describe, expect, it } from 'vitest'
import type { RowId } from './row'
import { isTreeKey, stepTo } from './step'
import { TREE_KEYS } from './treeKeys'
import { getShownRows } from '../fixtures/rows'

describe('the keys a tree answers', () => {
  it('are the ones a step is requested for by', () => {
    expect(TREE_KEYS.every(isTreeKey)).toBe(true)
  })

  it('are no other key', () => {
    expect(isTreeKey('Enter')).toBe(false)
    expect(isTreeKey('a')).toBe(false)
  })
})

describe('where a key takes the keyboard', () => {
  const visibleRows = getShownRows('work')
  const step = (from: RowId | null, key: Parameters<typeof stepTo>[2]) =>
    stepTo(visibleRows, from, key)

  it('moves a row down and a row up', () => {
    expect(step('work', 'ArrowDown')).toStrictEqual({ at: 'plans', turn: null })
    expect(step('plans', 'ArrowUp')).toStrictEqual({ at: 'work', turn: null })
  })

  it('stops at either end', () => {
    expect(step('loose', 'ArrowDown').at).toBe('loose')
    expect(step('work', 'ArrowUp').at).toBe('work')
  })

  it('lands on the first row from no row at all', () => {
    expect(step(null, 'ArrowUp')).toStrictEqual({ at: 'work', turn: null })
    expect(step('gone', 'End')).toStrictEqual({ at: 'work', turn: null })
  })

  it('goes to the ends', () => {
    expect(step('pages', 'Home').at).toBe('work')
    expect(step('pages', 'End').at).toBe('loose')
  })

  it('opens a shut row and stays on it', () => {
    expect(step('plans', 'ArrowRight')).toStrictEqual({
      at: 'plans',
      turn: { row: 'plans', isOpen: true },
    })
  })

  it('descends into a row already open', () => {
    expect(step('work', 'ArrowRight')).toStrictEqual({ at: 'plans', turn: null })
  })

  it('stays where there is nothing to descend into', () => {
    expect(step('pages', 'ArrowRight')).toStrictEqual({ at: 'pages', turn: null })
    expect(stepTo(getShownRows('work', 'empty'), 'empty', 'ArrowRight')).toStrictEqual({
      at: 'empty',
      turn: null,
    })
  })

  it('closes an open row and stays on it', () => {
    expect(step('work', 'ArrowLeft')).toStrictEqual({
      at: 'work',
      turn: { row: 'work', isOpen: false },
    })
  })

  it('climbs to the holder from a row that is shut', () => {
    expect(step('pages', 'ArrowLeft')).toStrictEqual({ at: 'work', turn: null })
    expect(step('plans', 'ArrowLeft')).toStrictEqual({ at: 'work', turn: null })
  })

  it('stays at the top level, where there is nothing to climb to', () => {
    expect(step('loose', 'ArrowLeft')).toStrictEqual({ at: 'loose', turn: null })
  })

  it('lands on the first row from no row at all, whichever key is pressed', () => {
    expect(step(null, 'ArrowDown')).toStrictEqual({ at: 'work', turn: null })
    expect(step(null, 'ArrowRight')).toStrictEqual({ at: 'work', turn: null })
  })

  it('has no drop target while nothing is drawn', () => {
    expect(stepTo([], null, 'ArrowDown')).toStrictEqual({ at: null, turn: null })
    expect(stepTo([], 'work', 'End')).toStrictEqual({ at: null, turn: null })
  })
})
