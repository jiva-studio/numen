import { formatBytes, getLanguage } from '@numen/ui'
import type { IndexState, VectorRecipe } from '@/entities/semantic-search'
import { t } from '@/shared/lib/t'
import type { VectorRecipeRow } from './searchSettings'

/** How far the vault is indexed under the recipe in use; empty while it is not known. */
function getProgressText({ size }: VectorRecipe, progress: IndexState['progress']): string {
  if (progress === undefined) return ''
  if (size === 0) return t('semanticSearch.waitingForVectors')
  return t('semanticSearch.indexedByMeaning', {
    vectors: progress.vectorCount,
    chunks: progress.chunkCount,
  })
}

/** The rows of the recipes: the current one first, with how far indexing is, then in the order the core lists them. */
export function getRecipeRows(
  recipes: readonly VectorRecipe[],
  progress?: IndexState['progress'],
): readonly VectorRecipeRow[] {
  const numbers = new Intl.NumberFormat(getLanguage())
  return [...recipes]
    .sort((first, second) => Number(second.isCurrent) - Number(first.isCurrent))
    .map((one) => {
      const width = numbers.format(one.width)
      const size = formatBytes(one.size)
      return {
        recipe: one.recipe,
        name: one.name === '' ? t('semanticSearch.unnamed') : one.name,
        detail:
          (one.isCurrent && getProgressText(one, progress)) || t('semanticSearch.dimensions', { width }),
        size,
        deletion: t('semanticSearch.vectorDetail', { width, size }),
        isCurrent: one.isCurrent,
      }
    })
}
