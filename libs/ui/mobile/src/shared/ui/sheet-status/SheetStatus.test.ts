import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import SheetStatus from './SheetStatus.vue'

const WORDS = { title: 'Could not sign in', detail: 'Could not sync the vault «Orchard»' }

describe('a status at the head of a sheet', () => {
  it('is a status that takes no tap by default', async () => {
    const status = mount(SheetStatus, { props: WORDS })
    expect(status.attributes('role')).toBe('status')
    expect(status.text()).toContain(WORDS.title)
    expect(status.text()).toContain(WORDS.detail)

    await status.trigger('click')

    expect(status.emitted('open')).toBeUndefined()
  })

  it('is a button that opens what solves the problem when it can be tapped', async () => {
    const status = mount(SheetStatus, { props: { ...WORDS, isTappable: true } })
    expect(status.element.tagName).toBe('BUTTON')
    expect(status.text()).toContain(WORDS.detail)

    await status.trigger('click')

    expect(status.emitted('open')).toHaveLength(1)
  })
})
