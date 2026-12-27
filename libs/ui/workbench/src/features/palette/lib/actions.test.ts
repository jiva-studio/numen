import { describe, expect, it } from 'vitest'
import { MANY } from '../fixtures/actions'
import { findKeptAction, placeActions } from './actions'

describe('the actions the panel draws', () => {
  it('draws every action when nothing has been typed', () => {
    expect(placeActions(MANY).map((one) => one.action.id)).toEqual([
      'travel',
      'open',
      'beside',
      'rename',
      'remove',
    ])
  })

  it('numbers them as they are drawn, so one number says which action', () => {
    expect(placeActions(MANY, 'open').map((one) => one.at)).toEqual([0, 1])
  })

  it('keeps only the actions the words are in, wherever in the name they stand', () => {
    expect(placeActions(MANY, 'note').map((one) => one.action.id)).toEqual(['open'])
    expect(placeActions(MANY, 'OPEN').map((one) => one.action.id)).toEqual(['open', 'beside'])
    expect(placeActions(MANY, '  plex  ').map((one) => one.action.id)).toEqual(['travel'])
  })

  it('keeps nothing when no name holds the words', () => {
    expect(placeActions(MANY, 'nowhere')).toEqual([])
  })

  it('marks the run the words stand in, and marks nothing where nothing was typed', () => {
    expect(placeActions(MANY, 'name')[0]?.name).toEqual([
      { text: 'Re', isHit: false },
      { text: 'name', isHit: true },
    ])
    expect(placeActions(MANY)[3]?.name).toEqual([{ text: 'Rename', isHit: false }])
  })

  it('marks the run when the words stand at the start of the name', () => {
    expect(placeActions(MANY, 'rena')[0]?.name).toEqual([
      { text: 'Rena', isHit: true },
      { text: 'me', isHit: false },
    ])
  })

  it('carries the key of an action a key reaches, and nothing for the rest', () => {
    expect(placeActions(MANY).map((one) => one.key)).toEqual([
      { icons: ['return'], letter: '' },
      { icons: ['shift', 'return'], letter: '' },
      null,
      null,
      null,
    ])
  })

  it('leaves an action its key wherever the words put it', () => {
    expect(placeActions(MANY, 'open')).toMatchObject([
      { action: { id: 'open' }, at: 0, key: { icons: ['shift', 'return'] } },
      { action: { id: 'beside' }, at: 1, key: null },
    ])
  })

  it('renders nothing when item has no actions', () => {
    expect(placeActions()).toEqual([])
    expect(placeActions([], 'open')).toEqual([])
  })
})

describe('a list of actions changing under the panel', () => {
  it('keeps the action it was on, wherever the words put it', () => {
    expect(findKeptAction(placeActions(MANY, 'open'), 'beside')).toBe(1)
    expect(findKeptAction(placeActions(MANY), 'beside')).toBe(2)
  })

  it('keeps it across a list offered again in arrays of its own', () => {
    const cloned = MANY.map((one) => ({ ...one }))

    expect(findKeptAction(placeActions(cloned), 'rename')).toBe(3)
  })

  it('passes it to the first action when the one it was on is gone', () => {
    expect(findKeptAction(placeActions(MANY, 'plex'), 'rename')).toBe(0)
  })

  it('takes it nowhere in a list holding none', () => {
    expect(findKeptAction([], 'rename')).toBe(-1)
    expect(findKeptAction(placeActions(MANY, 'nowhere'), 'rename')).toBe(-1)
  })
})
