import { formatBytes, getLanguage } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { VectorRecipe, VectorRecipeRow } from './types'

/** The rows of the recipes: the current one first, then by name. */
export function getRecipeRows(
  recipes: readonly VectorRecipe[],
  locale: string = getLanguage(),
): readonly VectorRecipeRow[] {
  const width = new Intl.NumberFormat(locale)
  return [...recipes]
    .sort((a, b) => Number(b.isCurrent) - Number(a.isCurrent))
    .map((one) => ({
      recipe: one.recipe,
      name: one.name === '' ? t('vectors.unnamed') : one.name,
      detail: t('vectors.detail', {
        width: width.format(one.width),
        size: formatBytes(one.size, locale),
      }),
      isCurrent: one.isCurrent,
    }))
}
