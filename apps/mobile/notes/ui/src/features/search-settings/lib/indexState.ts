import type { IndexProgress, VectorRecipe } from '@/entities/semantic-search'
import { WORDS } from '../words'

/** The stored vectors, how far the vault is indexed by meaning, and whether its first scan still runs. */
export interface IndexState {
  readonly recipes: readonly VectorRecipe[]
  readonly progress: IndexProgress | undefined
  readonly isScanning: boolean
}

/** Whether some chunk of the vault has no vector yet under the recipe in use. */
export function isEmbedding({ recipes, progress }: IndexState): boolean {
  if (progress !== undefined && progress.vectorCount < progress.chunkCount) return true
  return !recipes.some((one) => one.isCurrent && one.size > 0)
}

/** The lines that say how far indexing is: the first scan of the vault, then indexing by meaning while it is on. */
export function getIndexLines(index: IndexState, isSearchOn: boolean): readonly string[] {
  const lines = index.isScanning ? [WORDS.indexingNotes] : []
  if (!isSearchOn || !isEmbedding(index)) return lines
  const { progress } = index
  if (progress !== undefined && progress.vectorCount < progress.chunkCount)
    return [...lines, WORDS.indexedByMeaning(progress.vectorCount, progress.chunkCount)]
  return [...lines, WORDS.waitingForVectors]
}
