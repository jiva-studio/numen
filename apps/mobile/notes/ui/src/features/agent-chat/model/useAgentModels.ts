import { ref, shallowRef } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import type { AgentModel, ListModels } from '../lib/chat'
import { WORDS } from '../words'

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
    /**
     * The model a message is put to: the one chosen, else the first the agent lists. With none, it says why the list
     * could not be read, or that the agent lists no model.
     */
    getModel: async (): Promise<Result<AgentModel, string>> => {
      if (chosen.value) return asValue(chosen.value)
      if (models.value.length === 0) await load()
      const first = models.value.at(0)
      return first ? asValue(first) : asFailure(problem.value || WORDS.noModels)
    },
  }
}
