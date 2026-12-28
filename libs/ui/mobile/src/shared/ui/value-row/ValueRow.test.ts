import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ValueRow from './ValueRow.vue'

describe('a busy value row', () => {
  it('turns a named spinner in the place of its value', () => {
    const row = mount(ValueRow, {
      props: { title: 'Pump', value: '3A1F', isBusy: true, busyLabel: 'Stopping' },
    })

    expect(row.get('[role="status"]').attributes('aria-label')).toBe('Stopping')
    expect(row.attributes('aria-busy')).toBe('true')
    expect(row.text()).not.toContain('3A1F')
  })
})
