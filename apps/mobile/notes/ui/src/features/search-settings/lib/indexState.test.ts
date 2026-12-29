import { describe, expect, it } from 'vitest'
import type { IndexState } from '@/entities/semantic-search'
import { isEmbedding } from './indexState'

const RECIPE = {
  recipe: 'compute|e5-large|1024',
  name: 'Numen Compute',
  width: 1024,
  size: 4096,
  isCurrent: true,
}
const INDEXED: IndexState = {
  recipes: [RECIPE],
  progress: { vectorCount: 10, chunkCount: 10 },
  isScanning: false,
}
const EMBEDDING: IndexState = { ...INDEXED, progress: { vectorCount: 3, chunkCount: 10 } }

describe('isEmbedding', () => {
  it.each<[string, IndexState, boolean]>([
    ['every chunk has a vector', INDEXED, false],
    ['some chunk has no vector', EMBEDDING, true],
    ['the recipe in use has no vectors', { ...INDEXED, recipes: [] }, true],
    ['the progress is not known', { ...INDEXED, progress: undefined }, false],
  ])('is right when %s', (_kind, index, isExpected) => {
    expect(isEmbedding(index)).toBe(isExpected)
  })
})
