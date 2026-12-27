import { describe, expect, it } from 'vitest'
import { isConflictCopy } from './conflict-copies.js'

describe('isConflictCopy', () => {
  const files = [
    'Shopping list.md',
    'Shopping list (conflict 2026-11-23).md',
    'Shopping list (conflict 2026-11-23 2).md',
    'Food/Shopping list (conflict 2026-11-23).md',
    'Shopping lists (conflict 2026-11-23).md',
  ]
  const findCopies = (title: string): string[] => files.filter((file) => isConflictCopy(file, title))

  it('finds the copies of the note in its folder, with the number of a taken name', () => {
    expect(findCopies('Shopping list')).toStrictEqual([
      'Shopping list (conflict 2026-11-23).md',
      'Shopping list (conflict 2026-11-23 2).md',
    ])
  })

  it('finds the copies of a note of a folder and no copy of another note', () => {
    expect(findCopies('Food/Shopping list')).toStrictEqual(['Food/Shopping list (conflict 2026-11-23).md'])
    expect(findCopies('Groceries')).toStrictEqual([])
  })
})
