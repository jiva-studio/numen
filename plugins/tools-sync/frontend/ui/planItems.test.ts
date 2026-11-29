import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { getPlanItems } from './planItems'

const OFFERS = [
  { id: 'basic', name: 'Basic', size: '10 GB', price: '$5' },
  { id: 'plus', name: 'Plus', size: '100 GB', price: '$15' },
] as const

describe('getPlanItems', () => {
  it('marks the current plan disabled with a CurrentPlanName component showing the name and tag', () => {
    const items = getPlanItems(OFFERS, 'plus')
    const basic = items.find((one) => one.id === 'basic')
    const plus = items.find((one) => one.id === 'plus')

    expect(basic?.isDisabled).toBeUndefined()
    expect(basic?.component).toBeUndefined()
    expect(plus?.isDisabled).toBe(true)
    if (plus?.component === undefined) throw new Error('expected current plan component')

    const currentComponent = plus.component as { name?: string }
    expect(currentComponent.name).toBe('CurrentPlanName')

    const wrapper = mount(plus.component)
    const spans = wrapper.findAll('span')
    expect(spans).toHaveLength(2)
    expect(spans.at(0)?.text()).toBe('Plus')
    expect(spans.at(1)?.classes()).toContain('subscription__current-tag')
    expect(spans.at(1)?.text()).toBe('Current plan')
  })
})
