import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import type { AgentModel, ListModels } from '../lib/chat'
import { createAgentModel } from './createAgentModel'

const HERON: AgentModel = { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' }
const WREN: AgentModel = { connectionId: 'numen-agent', value: 'example/wren', title: 'Wren' }

function createList(...answers: Awaited<ReturnType<ListModels>>[]) {
  let asked = 0
  const list: ListModels = () => Promise.resolve(answers[Math.min(asked++, answers.length - 1)]!)
  return { list, getAsked: () => asked }
}

describe('createAgentModel', () => {
  it('puts each message to the first model the agent lists, and reads the list once', async () => {
    const lister = createList(asValue([HERON, WREN]))
    const model = createAgentModel(lister.list)
    expect(await model.getModel()).toStrictEqual(asValue(HERON))
    expect(await model.getModel()).toStrictEqual(asValue(HERON))
    expect(lister.getAsked()).toBe(1)
  })

  it('says that no model is available when the agent lists none', async () => {
    const model = createAgentModel(createList(asValue([])).list)
    expect(await model.getModel()).toStrictEqual(asFailure('No models available'))
  })

  it('says why no model is available when the list cannot be read', async () => {
    const model = createAgentModel(createList(asFailure('The chat did not start')).list)
    expect(await model.getModel()).toStrictEqual(asFailure('The chat did not start'))
  })

  it('reads the list again after it could not be read', async () => {
    const lister = createList(asFailure('The chat did not start'), asValue([HERON]))
    const model = createAgentModel(lister.list)
    await model.getModel()
    expect(await model.getModel()).toStrictEqual(asValue(HERON))
  })
})
