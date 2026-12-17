import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import {
  DeleteVectorRecipeResponseSchema,
  ErrorCode,
  ListVectorRecipesResponseSchema,
} from '@numen/protocol'
import { createVectorRecipeClient, type VectorRecipeRpc } from './vectorrecipes'

const createRpc = (overrides: Partial<VectorRecipeRpc> = {}): VectorRecipeRpc => ({
  listVectorRecipes: () =>
    Promise.resolve(
      create(ListVectorRecipesResponseSchema, {
        recipes: [
          {
            recipe: 'small|int8@0.4',
            name: 'Small model',
            width: 384,
            size: 41_600_000n,
            isCurrent: true,
          },
        ],
      }),
    ),
  deleteVectorRecipe: () => Promise.resolve(create(DeleteVectorRecipeResponseSchema, {})),
  ...overrides,
})

describe('createVectorRecipeClient', () => {
  it('reads each recipe with the bytes its vectors take', async () => {
    const recipes = await createVectorRecipeClient(createRpc()).list()

    expect(recipes).toEqual([
      {
        recipe: 'small|int8@0.4',
        name: 'Small model',
        width: 384,
        size: 41_600_000,
        isCurrent: true,
      },
    ])
  })

  it('sends the recipe to delete', async () => {
    const sent: unknown[] = []
    const client = createVectorRecipeClient(
      createRpc({
        deleteVectorRecipe: (request) => {
          sent.push(request)
          return Promise.resolve(create(DeleteVectorRecipeResponseSchema, {}))
        },
      }),
    )

    const result = await client.delete('wide|int8@0.4')

    expect(result.ok).toBe(true)
    expect(sent).toEqual([{ recipe: 'wide|int8@0.4' }])
  })

  it('returns the refusal to delete the current recipe as a failure', async () => {
    const client = createVectorRecipeClient(
      createRpc({
        deleteVectorRecipe: () =>
          Promise.resolve(
            create(DeleteVectorRecipeResponseSchema, { error: ErrorCode.RECIPE_IN_USE }),
          ),
      }),
    )

    const result = await client.delete('small|int8@0.4')

    expect(!result.ok && result.error.error).toBe('inUse')
  })

  it('returns another error code as a failure', async () => {
    const client = createVectorRecipeClient(
      createRpc({
        deleteVectorRecipe: () =>
          Promise.resolve(create(DeleteVectorRecipeResponseSchema, { error: ErrorCode.INTERNAL })),
      }),
    )

    const result = await client.delete('wide|int8@0.4')

    expect(!result.ok && result.error.error).toBe('failed')
  })
})
