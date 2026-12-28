import { asFailure, asValue, type Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import type { AgentModel, ListModels } from '../lib/chat'

/**
 * The model the agent answers with: the first one it lists. `getModel` reads the list until it gives a model, and
 * says why there is none.
 */
export function createAgentModel(list: ListModels) {
  let model: AgentModel | undefined
  let pending: Promise<Result<AgentModel, string>> | undefined

  async function readModel(): Promise<Result<AgentModel, string>> {
    const listed = await list()
    if (!listed.ok) return listed
    model = listed.value.at(0)
    return model ? asValue(model) : asFailure(t('chat.noModels'))
  }

  return {
    getModel: async (): Promise<Result<AgentModel, string>> => {
      if (model) return asValue(model)
      pending ??= readModel().finally(() => (pending = undefined))
      return pending
    },
  }
}
