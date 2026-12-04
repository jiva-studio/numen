/** The words a relation is counted in. */
import { describe, expect, it } from 'vitest'
import {
  formatCount,
  getOverflowCounts,
  getRelationName,
  RELATIONS,
  RELATION_NAMES,
} from './relation'

describe('counting a relation', () => {
  it('lists only the relations that left nodes out', () => {
    expect(getOverflowCounts({ child: 3, jump: 0, parent: 1 })).toEqual([
      ['child', 3],
      ['parent', 1],
    ])
  })

  it('uses the singular for one and the plural for every other count', () => {
    expect(formatCount('child', 1)).toBe('1 child')
    expect(formatCount('child', 0)).toBe('0 children')
    expect(formatCount('child', 3)).toBe('3 children')
    expect(formatCount('jump', 1)).toBe('1 jump')
    expect(formatCount('jump', 2)).toBe('2 jumps')
  })

  it('names one relation by its singular', () => {
    expect(getRelationName('parent')).toBe('parent')
  })
})

describe('the reference relation', () => {
  it('grows to the left and leans up, where a jump grows to the left and leans down', () => {
    expect(RELATIONS.reference).toMatchObject({ grows: 'left', lean: 'up' })
    expect(RELATIONS.jump).toMatchObject({ grows: 'left', lean: 'down' })
  })

  it('is listed between the jump and the sibling', () => {
    expect(RELATION_NAMES).toEqual(['parent', 'child', 'jump', 'reference', 'sibling'])
  })

  it('is counted in references', () => {
    expect(formatCount('reference', 1)).toBe('1 reference')
    expect(formatCount('reference', 0)).toBe('0 references')
    expect(formatCount('reference', 2)).toBe('2 references')
  })
})
