import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StatusStack from './StatusStack.vue'
import type { StackedStatus } from './StatusStack.types'

const ITEMS: readonly StackedStatus[] = [
  { id: 'pump', title: 'The pump stopped', detail: 'The beds are not watered', tone: 'alarm' },
  { id: 'seeds', title: 'Seeds run low', detail: 'Order more before March', tone: 'caution' },
  { id: 'gate', title: 'The gate is open', detail: '', tone: 'caution' },
]

const mountStack = (items: readonly StackedStatus[], spread = false) =>
  mount(StatusStack, {
    props: {
      items,
      spread,
      closeLabel: 'Dismiss',
      lessLabel: 'Show less',
      getMoreLabel: (count: number) => `+${count} more`,
    },
  })

describe('a status stack', () => {
  it('counts the cards under the first one on its control', () => {
    const stack = mountStack(ITEMS)
    expect(stack.get('[aria-expanded]').text()).toBe('+2 more')
  })

  it('spreads on its control and offers to gather again', async () => {
    const stack = mountStack(ITEMS)
    await stack.get('[aria-expanded]').trigger('click')
    expect(stack.emitted('update:spread')).toEqual([[true]])
    await stack.setProps({ spread: true })
    expect(stack.get('[aria-expanded]').attributes('aria-expanded')).toBe('true')
    expect(stack.get('[aria-expanded]').text()).toBe('Show less')
  })

  it('opens the first card of a gathered stack and leaves the stack gathered', async () => {
    const stack = mountStack(ITEMS)
    await stack.get('.status-card__open').trigger('click')
    expect(stack.emitted('open')).toEqual([['pump']])
    expect(stack.emitted('update:spread')).toBeUndefined()
  })

  it('opens a card by its id and dismisses one by its close control', async () => {
    const stack = mountStack(ITEMS, true)
    await stack.findAll('.status-card__open')[1]?.trigger('click')
    await stack.get('[aria-label="Dismiss: The gate is open"]').trigger('click')
    expect(stack.emitted('open')).toEqual([['seeds']])
    expect(stack.emitted('dismiss')).toEqual([['gate']])
  })

  it('gathers itself once one card is left', async () => {
    const stack = mountStack(ITEMS, true)
    await stack.setProps({ items: ITEMS.slice(0, 1) })
    expect(stack.emitted('update:spread')).toEqual([[false]])
  })

  it('draws an icon on a card that only tells of an event', () => {
    const stack = mountStack([
      { id: 'gate', title: 'The gate was opened', detail: '', tone: 'info' },
    ])
    expect(stack.find('.status-card svg.status-card__icon').exists()).toBe(true)
    expect(mountStack(ITEMS).find('.status-card__icon').exists()).toBe(false)
  })
})
