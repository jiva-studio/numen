import { describe, expect, it } from 'vitest'
import { getRecipeRows } from './getRecipeRows'

const CURRENT = { recipe: 'new', name: 'Numen Compute', width: 1024, size: 4096, isCurrent: true }
const OLD = { recipe: 'old', name: '', width: 384, size: 1024, isCurrent: false }

describe('the rows of the stored vectors', () => {
  it('has how far indexing is on the recipe in use and the size on each', () => {
    const rows = getRecipeRows([OLD, CURRENT], { vectorCount: 1200, chunkCount: 3400 })

    expect(rows.map(({ name, detail }) => [name, detail])).toStrictEqual([
      ['Numen Compute', '1,200 of 3,400 · 4 KB'],
      ['Unnamed source', '1 KB'],
    ])
  })

  it('waits for the first vector', () => {
    const [row] = getRecipeRows([{ ...CURRENT, size: 0 }], { vectorCount: 0, chunkCount: 10 })

    expect(row?.detail).toBe('Waiting to index notes.')
  })

  it('has the size while the progress is not known', () => {
    expect(getRecipeRows([CURRENT])[0]?.detail).toBe('4 KB')
  })
})
