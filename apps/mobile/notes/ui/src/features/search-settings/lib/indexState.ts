import type { IndexState } from '@/entities/semantic-search'

/** Whether some chunk of the vault has no vector yet under the recipe in use. */
export function isEmbedding({ recipes, progress }: IndexState): boolean {
  if (progress !== undefined && progress.vectorCount < progress.chunkCount) return true
  return !recipes.some((one) => one.isCurrent && one.size > 0)
}
