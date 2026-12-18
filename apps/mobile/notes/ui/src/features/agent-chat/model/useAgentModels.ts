import { ref, shallowRef } from 'vue'
import type { AgentModel, ListModels } from '../lib/chat'

/**
 * The models the agent answers with and the one chosen. Until one is chosen, the first the agent lists is used.
 * `load` reads the list again; a list that cannot be read keeps the one read before and says why in `problem`.
 */
export function useAgentModels(list: ListModels) {
  const models = shallowRef<readonly AgentModel[]>([])
  const chosen = shallowRef<AgentModel | null>(null)
  const problem = ref('')
  const isLoading = ref(false)
  let pending: Promise<void> | undefined

  async function readModels(): Promise<void> {
    const listed = await list()
    problem.value = listed.ok ? '' : listed.error
    if (listed.ok) models.value = listed.value
  }

  function load(): Promise<void> {
    if (pending) return pending
    isLoading.value = true
    pending = Promise.resolve()
      .then(readModels)
      .finally(() => {
        pending = undefined
        isLoading.value = false
      })
    return pending
  }

  return {
    models,
    chosen,
    problem,
    isLoading,
    load,
    choose: (model: AgentModel): void => {
      chosen.value = model
    },
    /** The model a message is put to: the one chosen, else the first the agent lists. */
    getModel: async (): Promise<AgentModel | null> => {
      if (chosen.value) return chosen.value
      if (models.value.length === 0) await load()
      return models.value[0] ?? null
    },
  }
}
