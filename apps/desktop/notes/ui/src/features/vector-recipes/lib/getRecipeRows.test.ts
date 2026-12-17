import { describe, expect, it } from 'vitest'
import { getRecipeRows } from './getRecipeRows'

describe('getRecipeRows', () => {
  it('puts the current recipe first and keeps the order of the others', () => {
    const rows = getRecipeRows(
      [
        { recipe: 'a', name: 'Alpha model', width: 768, size: 0, isCurrent: false },
        { recipe: 'b', name: 'Beta model', width: 384, size: 0, isCurrent: true },
        { recipe: 'c', name: 'Gamma model', width: 1024, size: 0, isCurrent: false },
      ],
      'en',
    )

    expect(rows.map((one) => one.name)).toEqual(['Beta model', 'Alpha model', 'Gamma model'])
  })

  it('shows the width and the space the vectors take', () => {
    const [row] = getRecipeRows(
      [{ recipe: 'a', name: 'Alpha model', width: 1024, size: 419_430_400, isCurrent: false }],
      'en',
    )

    expect(row?.detail).toBe('1,024 dimensions · 400.0 MB')
  })

  it('names a recipe kept before names were recorded', () => {
    const [row] = getRecipeRows(
      [{ recipe: 'a', name: '', width: 384, size: 0, isCurrent: false }],
      'en',
    )

    expect(row?.name).toBe('Unnamed source')
  })
})
