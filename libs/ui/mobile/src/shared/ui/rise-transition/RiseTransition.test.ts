import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import RiseTransition from './RiseTransition.vue'

function mountCards() {
  const card = ref<'found' | 'roles' | null>(null)
  let onLeft: () => void = () => undefined
  const wrapper = mount(
    defineComponent({
      setup: () => () =>
        h(RiseTransition, { mode: 'out-in', onAfterLeave: () => onLeft() }, () =>
          card.value ? [h('p', { key: card.value }, card.value)] : [],
        ),
    }),
    { global: { stubs: { transition: false } } },
  )
  const waitLeave = (): Promise<void> =>
    new Promise((resolve) => {
      onLeft = resolve
    })
  return { card, wrapper, waitLeave }
}

describe('a rise transition', () => {
  it('shows the card it is given and takes it away', async () => {
    const { card, wrapper, waitLeave } = mountCards()

    card.value = 'found'
    await nextTick()
    expect(wrapper.text()).toBe('found')

    const left = waitLeave()
    card.value = null
    await left
    await nextTick()
    expect(wrapper.text()).toBe('')
  })

  it('swaps one card for another after the first is removed', async () => {
    const { card, wrapper, waitLeave } = mountCards()
    card.value = 'found'
    await nextTick()

    const left = waitLeave()
    card.value = 'roles'
    await left
    await nextTick()

    expect(wrapper.findAll('p').map((one) => one.text())).toStrictEqual(['roles'])
  })
})
