import { formatBytes, getLanguage } from '@numen/ui'
import type { VectorRecipe } from '@/entities/semantic-search'
import { t } from '@/shared/lib/t'
import type { VectorRecipeRow } from './searchSettings'

/** The rows of the recipes: the current one first, then in the order the core lists them. */
export function getRecipeRows(
  recipes: readonly VectorRecipe[],
  locale: string = getLanguage(),
): readonly VectorRecipeRow[] {
  const width = new Intl.NumberFormat(locale)
  return [...recipes]
    .sort((first, second) => Number(second.isCurrent) - Number(first.isCurrent))
    .map((one) => ({
      recipe: one.recipe,
      name: one.name === '' ? t('semanticSearch.unnamed') : one.name,
      detail: t('semanticSearch.vectorDetail', { width: width.format(one.width), size: formatBytes(one.size, locale) }),
      isCurrent: one.isCurrent,
    }))
}
