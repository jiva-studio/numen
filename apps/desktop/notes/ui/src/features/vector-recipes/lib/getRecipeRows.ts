import { formatBytes } from '@numen/ui'
import { WORDS as words } from '../words'
import type { VectorRecipe, VectorRecipeRow } from './types'

/** The rows of the recipes: the current one first, then by name. */
export function getRecipeRows(
  recipes: readonly VectorRecipe[],
  locale?: string,
): readonly VectorRecipeRow[] {
  const width = new Intl.NumberFormat(locale)
  return [...recipes]
    .sort((a, b) => Number(b.isCurrent) - Number(a.isCurrent))
    .map((one) => ({
      recipe: one.recipe,
      name: one.name === '' ? words.unnamed : one.name,
      detail: words.detail(width.format(one.width), formatBytes(one.size, locale)),
      isCurrent: one.isCurrent,
    }))
}
