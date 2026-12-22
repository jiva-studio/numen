import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import type { AgentModel, ListModels } from '../lib/chat'
import { useAgentModels } from './useAgentModels'

const HERON: AgentModel = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }
const WREN: AgentModel = { connectionId: 'numen-agent', value: 'example/wren', title: 'Wren' }

function createList(...answers: Awaited<ReturnType<ListModels>>[]) {
  let asked = 0
  const list: ListModels = () => Promise.resolve(answers[Math.min(asked++, answers.length - 1)]!)
  return { list, getAsked: () => asked }
}

describe('useAgentModels', () => {
  it('puts a message to the first model the agent lists until one is chosen', async () => {
    const lister = createList(asValue([HERON, WREN]))
    const models = useAgentModels(lister.list)
    expect(await models.getModel()).toStrictEqual(asValue(HERON))
    models.choose(WREN)
    expect(await models.getModel()).toStrictEqual(asValue(WREN))
    expect(lister.getAsked()).toBe(1)
  })

  it('says that no model is available when the agent lists none', async () => {
    const models = useAgentModels(createList(asValue([])).list)
    expect(await models.getModel()).toStrictEqual(asFailure('No models available'))
  })

  it('says why no model is available when the list cannot be read', async () => {
    const models = useAgentModels(createList(asFailure('Numen Compute did not start')).list)
    expect(await models.getModel()).toStrictEqual(asFailure('Numen Compute did not start'))
  })

  it('keeps the models read before when the list cannot be read, and says why', async () => {
    const models = useAgentModels(
      createList(asValue([HERON]), asFailure('Numen Compute did not start')).list,
    )
    await models.load()
    await models.load()
    expect(models.models.value).toStrictEqual([HERON])
    expect(models.problem.value).toBe('Numen Compute did not start')
  })
})
