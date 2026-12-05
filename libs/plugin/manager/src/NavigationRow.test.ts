import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NavigationRow from './NavigationRow.vue'

describe('NavigationRow', () => {
  it('draws the name, the detail and a chevron, and no icon where it has no category', () => {
    const row = mount(NavigationRow, { props: { name: 'System', detail: 'File names' } })

    expect(row.text()).toContain('System')
    expect(row.text()).toContain('File names')
    expect(row.find('.navigation-row__glyph').exists()).toBe(false)
    expect(row.findAll('svg')).toHaveLength(1)
  })

  it('draws the icon of its category when it has one', () => {
    const row = mount(NavigationRow, {
      props: { name: 'Claude', detail: '', category: 'agents' },
    })

    expect(row.find('.navigation-row__glyph').exists()).toBe(true)
  })

  it('emits select on a click, and a static row is no button and emits nothing', async () => {
    const row = mount(NavigationRow, { props: { name: 'System', detail: '' } })
    await row.trigger('click')
    expect(row.emitted('select')).toHaveLength(1)

    const fixed = mount(NavigationRow, {
      props: { name: 'This device', detail: '', isStatic: true },
    })
    await fixed.trigger('click')
    expect(fixed.element.tagName).toBe('DIV')
    expect(fixed.emitted('select')).toBeUndefined()
    expect(fixed.find('svg').exists()).toBe(false)
  })
})
