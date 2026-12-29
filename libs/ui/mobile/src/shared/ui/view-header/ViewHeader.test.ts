import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ViewHeader from './ViewHeader.vue'

const mountHeader = (slots: { default?: string } = {}) =>
  mount(ViewHeader, { props: { title: 'Seeds', newLabel: 'New seed' }, slots })

describe('the header of a view', () => {
  it('shows the title as the heading of the view', () => {
    expect(mountHeader().get('h1').text()).toBe('Seeds')
  })

  it('emits new when its button is pressed', async () => {
    const header = mountHeader()
    await header.get('button[aria-label="New seed"]').trigger('click')
    expect(header.emitted('new')).toHaveLength(1)
  })

  it('shows the buttons of the view between the title and the button for a new item', async () => {
    const header = mountHeader({ default: '<button aria-label="Seed options" />' })
    const labels = header.findAll('button').map((button) => button.attributes('aria-label'))
    expect(labels).toEqual(['Seed options', 'New seed'])

    await header.get('button[aria-label="Seed options"]').trigger('click')
    expect(header.emitted('new')).toBeUndefined()
  })
})
