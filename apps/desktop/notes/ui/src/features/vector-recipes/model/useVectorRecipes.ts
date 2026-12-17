/**
 * The recipes the index keeps vectors of, read when the block is drawn, and the deletion of one: the list
 * is read again after it, and a refusal is kept to show.
 */
import { onMounted, ref, shallowRef } from 'vue'
import { runInBackground } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import type { VectorRecipesApi } from '../api/vectorRecipes'
import type { VectorRecipe } from '../lib/types'

export function useVectorRecipes(api: VectorRecipesApi) {
  const recipes = shallowRef<readonly VectorRecipe[]>([])
  const deleting = ref('')
  const problem = ref('')

  const load = async (): Promise<void> => {
    recipes.value = await api.list()
  }

  const report = (caughtError: unknown): void => {
    problem.value = formatError(caughtError)
  }

  const remove = async (recipe: string): Promise<void> => {
    if (deleting.value !== '') return
    deleting.value = recipe
    problem.value = ''
    try {
      const answer = await api.delete(recipe)
      if (!answer.ok) problem.value = answer.error
      await load()
    } catch (caughtError) {
      report(caughtError)
    } finally {
      deleting.value = ''
    }
  }

  onMounted(() => runInBackground(load(), report))

  return { recipes, deleting, problem, remove }
}
