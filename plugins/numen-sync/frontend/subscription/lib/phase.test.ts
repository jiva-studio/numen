import { describe, expect, it } from 'vitest'
import { canSendChanges } from './phase'

describe('canSendChanges', () => {
  it('takes the changes while the subscription runs and through its grace only', () => {
    const phases = ['', 'none', 'active', 'grace', 'readOnly', 'deleted'] as const

    expect(phases.filter((phase) => canSendChanges(phase))).toStrictEqual(['active', 'grace'])
  })
})
