import { describe, expect, it } from 'vitest'
import { getModelId, getModelSections } from './models'

const FLASH = { connectionId: 'numen-agent', value: 'example/flash', title: 'Flash' }
const HERON = { connectionId: 'numen-agent', value: 'example/heron', title: 'heron' }

describe('the sheet of models', () => {
  it('lists the models of the agent in one section, the one in use marked', () => {
    const [section] = getModelSections([FLASH, HERON], HERON, 'Model')
    expect(section?.title).toBe('Model')
    expect(section?.choices).toMatchObject([
      { id: getModelId(FLASH), name: 'Flash', initial: 'F', isCurrent: false },
      { id: getModelId(HERON), name: 'heron', initial: 'H', isCurrent: true },
    ])
  })

  it('marks none before a model is in use', () => {
    const [section] = getModelSections([FLASH], null, 'Model')
    expect(section?.choices[0]?.isCurrent).toBe(false)
  })
})
