import { formatBytes, getLanguage } from '@numen/ui'
import type { IndexState, VectorRecipe } from '@/entities/semantic-search'
import { t } from '@/shared/lib/t'
import type { VectorRecipeRow } from './searchSettings'

function getDetail(
  { isCurrent, size }: VectorRecipe,
  progress: IndexState['progress'],
  numbers: Intl.NumberFormat,
): string {
  if (!isCurrent || progress === undefined) return formatBytes(size)
  if (size === 0) return t('semanticSearch.waitingForVectors')
  return t('semanticSearch.storedOf', {
    vectors: numbers.format(progress.vectorCount),
    chunks: numbers.format(progress.chunkCount),
    size: formatBytes(size),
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
      return {
        recipe: one.recipe,
        name: one.name === '' ? t('semanticSearch.unnamed') : one.name,
        detail: getDetail(one, progress, numbers),
        deletion: t('semanticSearch.vectorDetail', { width, size: formatBytes(one.size) }),
        isCurrent: one.isCurrent,
      }
    })
}
