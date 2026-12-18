import { formatBytes } from '@numen/ui'
import { WORDS } from '../words'
import type { VectorRecipe } from '@/entities/semantic-search'
import type { VectorRecipeRow } from './searchSettings'

/** The rows of the recipes: the current one first, then in the order the core lists them. */
export function getRecipeRows(
  recipes: readonly VectorRecipe[],
  locale?: string,
): readonly VectorRecipeRow[] {
  const width = new Intl.NumberFormat(locale)
  return [...recipes]
    .sort((first, second) => Number(second.isCurrent) - Number(first.isCurrent))
    .map((one) => ({
      recipe: one.recipe,
      name: one.name === '' ? WORDS.unnamed : one.name,
      detail: WORDS.detail(width.format(one.width), formatBytes(one.size, locale)),
      isCurrent: one.isCurrent,
    }))
}
