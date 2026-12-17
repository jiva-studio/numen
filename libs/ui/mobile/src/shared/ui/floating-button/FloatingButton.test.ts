import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FloatingButton from './FloatingButton.vue'

describe('a floating button', () => {
  it('is named by its label when it shows only an icon', () => {
    const button = mount(FloatingButton, {
      props: { label: 'Back' },
      slots: { default: '<svg />' },
    })
    expect(button.attributes('aria-label')).toBe('Back')
    expect(button.text()).toBe('')
  })

  it('is named by its text when it shows one', () => {
    const button = mount(FloatingButton, { props: { label: 'Edit', text: 'Edit' } })
    expect(button.attributes('aria-label')).toBeUndefined()
    expect(button.text()).toBe('Edit')
  })

  it('passes a press on to whoever listens', async () => {
    const button = mount(FloatingButton, { props: { label: 'Back' } })
    await button.trigger('click')
    expect(button.emitted('click')).toHaveLength(1)
  })

  it('focuses the button through focus()', () => {
    const button = mount(FloatingButton, { props: { label: 'Back' }, attachTo: document.body })
    button.vm.focus()
    expect(document.activeElement).toBe(button.element)
    button.unmount()
  })
})
