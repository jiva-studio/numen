import { describe, expect, it } from 'vitest'
import { buildModelMenuItems } from './menuItems'

describe('model picker rows', () => {
  it('gives each unavailable catalog one disabled row with a stable id', () => {
    const option = {
      agentId: 'orchard',
      agentTitle: 'Orchard',
      modelId: 'pear',
      modelTitle: 'Pear',
      isAvailable: true,
    }
    const items = buildModelMenuItems({
      options: [
        option,
        { ...option, modelId: 'apple' },
        { ...option, agentId: 'meadow', agentTitle: 'Meadow' },
        { ...option, agentId: 'garden', agentTitle: 'Garden', isAvailable: false },
      ],
      pendingAgentIds: ['orchard', 'meadow'],
      failedAgentIds: ['meadow'],
      loadingLabel: 'Loading',
      failedLabel: 'Failed',
    })
    expect(items).toStrictEqual([
      { id: 'orchard:loading', group: 'Orchard', text: 'Loading', isDisabled: true },
      { id: 'meadow:failed', group: 'Meadow', text: 'Failed', isDisabled: true },
      { id: 'garden:pear', group: 'Garden', text: 'Pear', isDisabled: true },
    ])
  })
})
