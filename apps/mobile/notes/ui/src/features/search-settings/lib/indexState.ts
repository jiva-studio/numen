import type { IndexState } from '@/entities/semantic-search'
import { t } from '@/shared/lib/t'

/** Whether some chunk of the vault has no vector yet under the recipe in use. */
export function isEmbedding({ recipes, progress }: IndexState): boolean {
  if (progress !== undefined && progress.vectorCount < progress.chunkCount) return true
  return !recipes.some((one) => one.isCurrent && one.size > 0)
}

/**
 * The lines that say how far indexing is: the first scan of the vault, then indexing by meaning while it is on. An index
 * not read yet has none.
 */
export function getIndexLines(
  index: IndexState | undefined,
  isSearchOn: boolean,
): readonly string[] {
  if (index === undefined) return []
  const lines = index.isScanning ? [t('semanticSearch.indexingNotes')] : []
  if (!isSearchOn || !isEmbedding(index)) return lines
  const { progress } = index
  if (progress !== undefined && progress.vectorCount < progress.chunkCount)
    return [...lines, t('semanticSearch.indexedByMeaning', { vectors: progress.vectorCount, chunks: progress.chunkCount })]
  return [...lines, t('semanticSearch.waitingForVectors')]
}
