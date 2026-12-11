import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import Fingerprint from './Fingerprint.vue'

const VALUE = 'F9D2 40ED 59AF 4B0D 55BB 09D1 D750 C8AD'

describe('a fingerprint', () => {
  it('renders the whole value', () => {
    expect(mount(Fingerprint, { props: { value: VALUE } }).text()).toBe(VALUE)
  })

  it('keeps the last two groups in a part of their own', () => {
    const tail = mount(Fingerprint, { props: { value: VALUE } }).find('.fingerprint__tail')
    expect(tail.text()).toBe('D750 C8AD')
  })

  it('holds the whole value in the label and shows no tooltip', async () => {
    const wrapper = mount(Fingerprint, { props: { value: VALUE }, attachTo: document.body })
    expect(wrapper.attributes('aria-label')).toBe(VALUE)
    await wrapper.trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')).toBeNull()
    wrapper.unmount()
  })

  it('shows the first and the last group when short and the whole value in a tooltip on hover', async () => {
    const wrapper = mount(Fingerprint, {
      props: { value: VALUE, isShort: true },
      attachTo: document.body,
    })
    expect(wrapper.find('.fingerprint__keep').text()).toBe('F9D2')
    expect(wrapper.find('.fingerprint__gap').exists()).toBe(true)
    expect(wrapper.find('.sr-only').text()).toBe('40ED 59AF 4B0D 55BB 09D1 D750')
    expect(wrapper.findAll('.sr-only')).toHaveLength(1)
    expect(wrapper.attributes('aria-label')).toBe(VALUE)
    await wrapper.trigger('mouseenter')
    expect(document.body.querySelector('[role="tooltip"]')?.textContent?.trim()).toBe(VALUE)
    wrapper.unmount()
  })

  it('opens the tooltip on keyboard focus and closes it on blur when short', async () => {
    const wrapper = mount(Fingerprint, {
      props: { value: VALUE, isShort: true },
      attachTo: document.body,
    })
    expect(wrapper.attributes('tabindex')).toBe('0')
    await wrapper.trigger('focus')
    const tooltip = document.body.querySelector('[role="tooltip"]')
    expect(tooltip?.textContent?.trim()).toBe(VALUE)
    expect(wrapper.attributes('aria-describedby')).toBe(tooltip?.id)
    await wrapper.trigger('blur')
    expect(document.body.querySelector('[role="tooltip"]')).toBeNull()
    expect(wrapper.attributes('aria-describedby')).toBeUndefined()
    wrapper.unmount()
  })
})
