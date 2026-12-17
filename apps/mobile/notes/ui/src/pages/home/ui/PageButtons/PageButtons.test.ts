import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PageButtons from './PageButtons.vue'

describe('the buttons of a page', () => {
  it('offer Back, and Edit or Done for a note', async () => {
    const buttons = mount(PageButtons, { props: { isNote: true, isEditing: false } })
    expect(buttons.text()).toBe('Edit')
    await buttons.get('[aria-label="Back"]').trigger('click')
    await buttons.findAll('button')[1]!.trigger('click')
    expect(buttons.emitted('back')).toHaveLength(1)
    expect(buttons.emitted('edit')).toHaveLength(1)
    await buttons.setProps({ isEditing: true })
    expect(buttons.text()).toBe('Done')
  })

  it('offer Back alone for a chat or Numen Sync', () => {
    const buttons = mount(PageButtons, { props: { isNote: false, isEditing: false } })
    expect(buttons.findAll('button')).toHaveLength(1)
  })
})
