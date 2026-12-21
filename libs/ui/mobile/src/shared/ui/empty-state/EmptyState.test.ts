import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import EmptyState from './EmptyState.vue'

describe('an empty state', () => {
  it('says what is empty, how to fill it, and asks for the action on its button', async () => {
    const empty = mount(EmptyState, {
      props: {
        title: 'No notes in this vault',
        hint: 'Create a note to see it here.',
        actionLabel: 'Create note',
      },
    })

    expect(empty.text()).toContain('No notes in this vault')
    expect(empty.text()).toContain('Create a note to see it here.')
    await empty.get('button').trigger('click')

    expect(empty.emitted('act')).toHaveLength(1)
  })

  it('is one line with no button when it has no hint and no action', () => {
    const empty = mount(EmptyState, { props: { title: 'No matches' } })

    expect(empty.text()).toBe('No matches')
    expect(empty.find('button').exists()).toBe(false)
  })
})
