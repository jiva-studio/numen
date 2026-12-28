/** The calls of the recipes the index keeps vectors of: the list, and the deletion of one. */
import type { VectorRecipeClient } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { VectorRecipe } from '../lib/types'
import { t } from '@/shared/lib/t'

/** The calls of the recipes over `client`. */
export const createVectorRecipesApi = (client: VectorRecipeClient) => ({
  /** Every recipe the index keeps vectors of. */
  list: async (): Promise<readonly VectorRecipe[]> =>
    (await client.list()).map((one) => ({
      recipe: one.recipe,
      name: one.name,
      width: one.width,
      size: one.size,
      isCurrent: one.isCurrent,
    })),

  /** Deletes the vectors of `recipe`; the failure is the text the person reads. */
  delete: async (recipe: string): Promise<Result<undefined, string>> => {
    const answer = await client.delete(recipe)
    if (answer.ok) return asValue(undefined)
    return asFailure(
      answer.error.error === 'inUse' ? t('vectors.inUseDetail') : answer.error.message,
    )
  },
})

export type VectorRecipesApi = ReturnType<typeof createVectorRecipesApi>
