import { mount } from '@vue/test-utils'
import { Leaf } from '@lucide/vue'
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

describe('the icon of a value row', () => {
  it('is drawn before the name and hidden from a screen reader', () => {
    const row = mount(ValueRow, { props: { title: 'Pump', icon: Leaf, isStatic: true } })

    expect(row.element.firstElementChild).toBe(row.getComponent(Leaf).element)
    expect(row.getComponent(Leaf).attributes('aria-hidden')).toBe('true')
  })

  it('is absent from a row that names none', () => {
    const row = mount(ValueRow, { props: { title: 'Pump', isStatic: true } })

    expect(row.find('svg').exists()).toBe(false)
  })
})

describe('the chevron of a value row', () => {
  it.each([
    ['a row that opens a page', {}, true],
    ['a row of a list to choose from', { isChoice: true }, false],
  ])('of %s', async (_kind, props, isShown) => {
    const row = mount(ValueRow, { props: { title: 'Plus', ...props } })

    expect(row.find('.value-row__chevron').exists()).toBe(isShown)
    await row.trigger('click')
    expect(row.emitted('open')).toHaveLength(1)
  })
})
