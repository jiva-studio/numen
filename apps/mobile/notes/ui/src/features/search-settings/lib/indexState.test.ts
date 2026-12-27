/** The lines that say how far the vault is indexed. */
import { describe, expect, it } from 'vitest'
import type { IndexState } from '@/entities/semantic-search'
import { WORDS } from '../words'
import { getIndexLines } from './indexState'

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

describe('getIndexLines', () => {
  it.each<[string, IndexState | undefined, boolean, readonly string[]]>([
    ['an index not read yet', undefined, true, []],
    ['an index with a vector for every chunk', INDEXED, true, []],
    ['an index with chunks without a vector', EMBEDDING, true, [WORDS.indexedByMeaning(3, 10)]],
    ['such an index while semantic search is off', EMBEDDING, false, []],
    [
      'an index with no vectors of the recipe in use',
      { ...INDEXED, recipes: [] },
      true,
      [WORDS.waitingForVectors],
    ],
    ['an index whose progress is not known', { ...INDEXED, progress: undefined }, true, []],
    ['the first scan of the vault', { ...INDEXED, isScanning: true }, false, [WORDS.indexingNotes]],
    [
      'the first scan and then the vectors',
      { ...EMBEDDING, isScanning: true },
      true,
      [WORDS.indexingNotes, WORDS.indexedByMeaning(3, 10)],
    ],
  ])('are right for %s', (_kind, index, isSearchOn, lines) => {
    expect(getIndexLines(index, isSearchOn)).toStrictEqual(lines)
  })
})
