/** What the card shows with no subscription: what Numen Sync does and the two links that open the dialogs. */
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SubscribeStart from './SubscribeStart.vue'

const render = (canChoosePlan = true, canLinkKey = true) =>
  mount(SubscribeStart, { props: { canChoosePlan, canLinkKey } })

const findLink = (wrapper: ReturnType<typeof render>, text: string) =>
  wrapper.findAll('button').find((one) => one.text() === text)

describe('SubscribeStart', () => {
  it('says what Numen Sync does and offers Choose a plan and I have a key', () => {
    const wrapper = render()

    expect(wrapper.get('h3').text()).toBe('Sync your vaults between your devices')
    expect(wrapper.text()).toContain('Pick the storage you need, change it any time.')
    expect(wrapper.findAll('button').map((one) => one.text())).toStrictEqual([
      'Choose a plan',
      'I have a key',
    ])
  })

  it('emits choose-plan from Choose a plan and link-key from I have a key', async () => {
    const wrapper = render()

    await findLink(wrapper, 'Choose a plan')?.trigger('click')
    await findLink(wrapper, 'I have a key')?.trigger('click')

    expect(wrapper.emitted('choose-plan')).toHaveLength(1)
    expect(wrapper.emitted('link-key')).toHaveLength(1)
  })

  it('offers only the link it is allowed', () => {
    expect(render(false, true).findAll('button').map((one) => one.text())).toStrictEqual([
      'I have a key',
    ])
    expect(render(true, false).findAll('button').map((one) => one.text())).toStrictEqual([
      'Choose a plan',
    ])
  })
})
