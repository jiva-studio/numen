import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PageButtons from './PageButtons.vue'

describe('the buttons of a page', () => {
  it('offer Back, and Edit or Done for a note', async () => {
    const buttons = mount(PageButtons, { props: { isNote: true, isEditing: false } })
    await buttons.get('[aria-label="Back"]').trigger('click')
    await buttons.get('[aria-label="Edit"]').trigger('click')
    expect(buttons.emitted('back')).toHaveLength(1)
    expect(buttons.emitted('edit')).toHaveLength(1)
    await buttons.setProps({ isEditing: true })
    expect(buttons.find('[aria-label="Edit"]').exists()).toBe(false)
    expect(buttons.find('[aria-label="Done"]').exists()).toBe(true)
  })

  it('offer Back alone for a chat or Numen Sync', () => {
    const buttons = mount(PageButtons, { props: { isNote: false, isEditing: false } })
    expect(buttons.findAll('button')).toHaveLength(1)
  })
})
