/** The recipes of the index read and deleted through the real client, over a core that answers in memory. */
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { create } from '@bufbuild/protobuf'
import {
  DeleteVectorRecipeResponseSchema,
  ErrorCode,
  ListVectorRecipesResponseSchema,
  type VectorRecipe as WireRecipe,
} from '@numen/protocol'
import { createVectorRecipeClient, createVectorRecipeRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createVectorRecipesApi } from '../api/vectorRecipes'
import { WORDS as words } from '../words'
import { useVectorRecipes } from './useVectorRecipes'

const SMALL = { recipe: 'small|int8@0.4', name: 'Small model', width: 384, isCurrent: true }
const WIDE = { recipe: 'wide|int8@0.4', name: 'Wide model', width: 1024, isCurrent: false }

/** A core that keeps the recipes given and refuses to delete the current one. */
const createCore = () => {
  const kept: Omit<WireRecipe, '$typeName' | 'size'>[] = [SMALL, WIDE]
  const transport = createCoreTransport({
    vectorRecipes: {
      listVectorRecipes: () =>
        create(ListVectorRecipesResponseSchema, {
          recipes: kept.map((one) => ({ ...one, size: BigInt(one.width * 1000) })),
        }),
      deleteVectorRecipe: ({ recipe }) => {
        const at = kept.findIndex((one) => one.recipe === recipe)
        if (kept[at]?.isCurrent)
          return create(DeleteVectorRecipeResponseSchema, { error: ErrorCode.RECIPE_IN_USE })
        if (at >= 0) kept.splice(at, 1)
        return create(DeleteVectorRecipeResponseSchema, {})
      },
    },
  })
  return createVectorRecipesApi(createVectorRecipeClient(createVectorRecipeRpc(transport)))
}

const mountRecipes = () => {
  let state: ReturnType<typeof useVectorRecipes> | undefined
  mount(
    defineComponent({
      setup() {
        state = useVectorRecipes(createCore())
        return () => h('div')
      },
    }),
  )
  if (!state) throw new Error('the composable did not run')
  return state
}

describe('useVectorRecipes', () => {
  it('reads the recipes when it is drawn', async () => {
    const state = mountRecipes()
    await flushPromises()

    expect(state.recipes.value.map((one) => one.name)).toEqual(['Small model', 'Wide model'])
    expect(state.recipes.value[1]?.size).toBe(1_024_000)
  })

  it('deletes a recipe and reads the list again', async () => {
    const state = mountRecipes()
    await flushPromises()

    await state.remove(WIDE.recipe)

    expect(state.recipes.value.map((one) => one.name)).toEqual(['Small model'])
    expect(state.problem.value).toBe('')
    expect(state.deleting.value).toBe('')
  })

  it('shows why the current recipe is not deleted', async () => {
    const state = mountRecipes()
    await flushPromises()

    await state.remove(SMALL.recipe)

    expect(state.problem.value).toBe(words.inUse)
    expect(state.recipes.value).toHaveLength(2)
  })
})
