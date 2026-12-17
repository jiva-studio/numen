/**
 * The recipes the index keeps vectors of: one for each search source the core was fitted to. The core
 * deletes none of them by itself; a person deletes the ones they do not use.
 */
import type { Client } from '@connectrpc/connect'
import { ErrorCode as ProtoErrorCode, type VectorRecipeService } from '@numen/protocol'
import { asFailure, asValue, formatErrorCodeMessage, type Failure, type Result } from '@numen/result'

/** One recipe the index keeps vectors of. */
export interface VectorRecipe {
  /** The key the vectors are kept under, opaque to the window. */
  readonly recipe: string
  /** The name of the search source that made the vectors; empty for vectors kept before names were recorded. */
  readonly name: string
  readonly width: number
  /** The bytes the vectors take in the index. */
  readonly size: number
  /** Whether search answers by these vectors now. */
  readonly isCurrent: boolean
}

/** Why a deletion was refused. */
type VectorRecipeErrorCode = 'inUse' | 'failed'

/** A served refusal with the reason the core gives. */
export type VectorRecipeFailure = Failure<VectorRecipeErrorCode>

/** The calls of VectorRecipeService the recipes are listed and deleted through. */
export type VectorRecipeRpc = Pick<
  Client<typeof VectorRecipeService>,
  'listVectorRecipes' | 'deleteVectorRecipe'
>

/** The recipes of the index. */
export interface VectorRecipeClient {
  list(): Promise<readonly VectorRecipe[]>
  delete(recipe: string): Promise<Result<undefined, VectorRecipeFailure>>
}

/** The recipes of the index, listed and deleted through a VectorRecipeService client. */
export const createVectorRecipeClient = (rpc: VectorRecipeRpc): VectorRecipeClient => ({
  list: async () => {
    const answer = await rpc.listVectorRecipes({})
    return answer.recipes.map((one) => ({
      recipe: one.recipe,
      name: one.name,
      width: one.width,
      size: Number(one.size),
      isCurrent: one.isCurrent,
    }))
  },
  delete: async (recipe) => {
    const answer = await rpc.deleteVectorRecipe({ recipe })
    if (answer.error === ProtoErrorCode.UNSPECIFIED) return asValue(undefined)
    return asFailure({
      error: answer.error === ProtoErrorCode.RECIPE_IN_USE ? 'inUse' : 'failed',
      message: formatErrorCodeMessage(answer.error),
    })
  },
})
