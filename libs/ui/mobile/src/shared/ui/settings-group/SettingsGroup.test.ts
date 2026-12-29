import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import SettingsGroup from './SettingsGroup.vue'

const slots = { default: '<button type="button">Seeds</button>' }

describe('the note of a settings group', () => {
  it('follows the rows', () => {
    const group = mount(SettingsGroup, {
      props: { title: 'Garden shed', note: 'Seeds are counted at dawn.' },
      slots,
    })

    expect(group.text()).toMatch(/^Garden shed\s*Seeds\s*Seeds are counted at dawn\.$/)
  })

  it('is absent from a group without one', () => {
    const group = mount(SettingsGroup, { slots })

    expect(group.find('p').exists()).toBe(false)
  })
})
