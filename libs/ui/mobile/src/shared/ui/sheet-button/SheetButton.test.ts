import { mount } from '@vue/test-utils'
import { Settings } from '@lucide/vue'
import { describe, expect, it } from 'vitest'
import SheetButton from './SheetButton.vue'

describe('a sheet button', () => {
  it('is a button named by its label', () => {
    const button = mount(SheetButton, { props: { label: 'Settings', icon: Settings } })

    expect(button.element.tagName).toBe('BUTTON')
    expect(button.text()).toBe('Settings')
  })

  it('passes a tap on', async () => {
    let taps = 0
    const button = mount(SheetButton, {
      props: { label: 'Settings', icon: Settings },
      attrs: { onClick: () => (taps += 1) },
    })

    await button.trigger('click')

    expect(taps).toBe(1)
  })
})
