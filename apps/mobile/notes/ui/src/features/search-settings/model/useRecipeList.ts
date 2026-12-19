import { onScopeDispose, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { VectorRecipe } from '@/entities/semantic-search'

interface RecipeListOptions {
  readonly list: () => Promise<readonly VectorRecipe[]>
  readonly timer: Timer
  readonly isSearchOn: () => boolean
  readonly report: (error: unknown) => void
}

const refreshDelay = 2000

/** Reads the stored vectors while the settings screen waits for indexing. */
export function useRecipeList({ list, timer, isSearchOn, report }: RecipeListOptions) {
  const recipes = shallowRef<readonly VectorRecipe[]>([])
  let refresh: number | undefined
  let generation = 0
  let isClosed = false

  function stopRefresh(): void {
    if (refresh !== undefined) timer.stop(refresh)
    refresh = undefined
  }

  onScopeDispose(() => {
    isClosed = true
    generation++
    stopRefresh()
  })

  function refreshWhileIndexing(): void {
    if (!isSearchOn() || recipes.value.some((one) => one.isCurrent && one.size > 0)) return
    refresh = timer.start(() => {
      refresh = undefined
      loadRecipes().catch(report)
    }, refreshDelay)
  }

  async function loadRecipes(): Promise<void> {
    if (isClosed) return
    stopRefresh()
    const read = ++generation
    const listed = await list()
    if (read !== generation) return
    recipes.value = listed
    refreshWhileIndexing()
  }

  return { recipes, loadRecipes }
}
