import { describe, expect, it } from 'vitest'
import { stepTo } from '@numen/ui'
import { createGroup, createItem, SECTIONS } from '../fixtures/items'
import {
  arrangeGroups,
  canChoose,
  canLandOn,
  findKeptPlace,
  flatten,
  getSteppedIndex,
} from './item'

describe('one list drawn in groups', () => {
  it('numbers the items across the groups in the order they are drawn', () => {
    expect(flatten(SECTIONS).map((place) => place.item.id)).toEqual(['one', 'two', 'three', 'four'])
  })
})

describe('what may be landed on', () => {
  it('passes over an item that is turned off', () => {
    expect(canChoose(createItem('one', { isDisabled: true }))).toBe(false)
  })

  it('passes over an item with nothing that can be done to it', () => {
    expect(canChoose({ id: 'one', title: 'one' })).toBe(false)
    expect(canChoose({ id: 'one', title: 'one', actions: [] })).toBe(false)
  })

  it('lands on an item that offers something', () => {
    expect(canChoose(createItem('one'))).toBe(true)
  })
})

describe('walking the list', () => {
  const places = flatten(SECTIONS)

  it('crosses a group without stopping between them', () => {
    expect(stepTo(places, { from: 1, by: 1 }, canLandOn)).toBe(3)
  })

  it('passes over what cannot be chosen on the way back too', () => {
    expect(stepTo(places, { from: 3, by: -1 }, canLandOn)).toBe(1)
  })
})

describe('walking a list where every row can be landed on', () => {
  it('wraps at either end', () => {
    expect(getSteppedIndex(3, 2, 1)).toBe(0)
    expect(getSteppedIndex(3, 0, -1)).toBe(2)
  })

  it('is requested for the first by counting from nowhere', () => {
    expect(getSteppedIndex(3, -1, 1)).toBe(0)
  })

  it('selects nothing in a list with nothing in it', () => {
    expect(getSteppedIndex(0, -1, 1)).toBe(-1)
  })
})

describe('a group arriving under the keyboard', () => {
  it('keeps the item it was on, wherever the arriving answers put it', () => {
    const before = flatten([createGroup('names', [createItem('one')])])
    const after = flatten([
      createGroup('names', [createItem('nought'), createItem('one')]),
      createGroup('text', [createItem('two')]),
    ])

    expect(findKeptPlace(before, 'one')).toBe(0)
    expect(findKeptPlace(after, 'one')).toBe(1)
  })

  it('passes the keyboard to the first item when the one it was on is gone', () => {
    expect(findKeptPlace(flatten(SECTIONS), 'vanished')).toBe(0)
  })

  it('passes it on when the item it was on is still there and turned off', () => {
    expect(findKeptPlace(flatten(SECTIONS), 'three')).toBe(0)
  })

  it('takes the keyboard nowhere when nothing is left to land on', () => {
    expect(findKeptPlace([], 'one')).toBe(-1)
  })
})

describe('which group remains where', () => {
  it('draws a group holding items once, whether or not it is working or has something to say', () => {
    const busy = createGroup('names', [createItem('one')], { isWorking: true })
    const textGroup = createGroup('text', [createItem('two')], { silence: 'nothing' })
    expect(arrangeGroups([busy, textGroup]).map((one) => one.id)).toEqual(['names', 'text'])
  })

  const itemGroup = createGroup('names', [createItem('one')])
  const empty = createGroup('text', [], { silence: 'nothing to search with' })
  const alsoEmpty = createGroup('meaning', [], { isWorking: true })

  it('keeps the groups holding something in the order they were offered', () => {
    const also = createGroup('text', [createItem('two')])
    expect(arrangeGroups([itemGroup, also]).map((one) => one.id)).toEqual(['names', 'text'])
    expect(arrangeGroups([also, itemGroup]).map((one) => one.id)).toEqual(['text', 'names'])
  })

  it('sends a group holding nothing to the foot', () => {
    expect(arrangeGroups([empty, itemGroup]).map((one) => one.id)).toEqual(['names', 'text'])
  })

  it('keeps the groups holding nothing in the order they were offered', () => {
    expect(arrangeGroups([empty, itemGroup, alsoEmpty]).map((one) => one.id)).toEqual([
      'names',
      'text',
      'meaning',
    ])
  })

  it('draws a group that answered with nothing nowhere', () => {
    const reply = createGroup('text', [])
    expect(arrangeGroups([itemGroup, reply]).map((one) => one.id)).toEqual(['names'])
    expect(arrangeGroups([reply]).map((one) => one.id)).toEqual([])
  })

  it('draws a group holding nothing while it is still working', () => {
    expect(
      arrangeGroups([createGroup('meaning', [], { isWorking: true })]).map((one) => one.id),
    ).toEqual(['meaning'])
  })

  it('draws a group that could not be requested, with what it has to say', () => {
    const noQuery = createGroup('meaning', [], { silence: 'the vault could not answer' })
    expect(arrangeGroups([noQuery]).map((one) => one.id)).toEqual(['meaning'])
  })

  it('leaves what the keyboard counts exactly where it was', () => {
    const groups = [
      empty,
      itemGroup,
      alsoEmpty,
      createGroup('more', [createItem('two'), createItem('three')]),
    ]
    expect(flatten(arrangeGroups(groups)).map((place) => place.item.id)).toEqual(
      flatten(groups).map((place) => place.item.id),
    )
  })
})
