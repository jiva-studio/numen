import { mount } from '@vue/test-utils'
import { Mic, NotebookPen } from '@lucide/vue'
import { describe, expect, it } from 'vitest'
import PermissionCard from './PermissionCard.vue'

const mountCard = () =>
  mount(PermissionCard, {
    props: {
      title: 'Allow the gardener?',
      text: 'It reads the plans of your beds.',
      rows: [
        { icon: NotebookPen, data: 'Plans', receiver: 'The nursery' },
        { icon: Mic, data: 'Voice', receiver: 'This phone' },
      ],
      policyLabel: 'Privacy Policy',
      refuseLabel: 'Not now',
      allowLabel: 'Allow',
    },
  })

describe('a permission card', () => {
  it('names each kind of data with its receiver', () => {
    const card = mountCard()
    expect(card.attributes('aria-label')).toBe('Allow the gardener?')
    expect(card.findAll('dt').map((one) => one.text())).toEqual(['Plans', 'Voice'])
    expect(card.findAll('dd').map((one) => one.text())).toEqual(['The nursery', 'This phone'])
  })

  it.each([
    ['Allow', 'allow'],
    ['Not now', 'refuse'],
    ['Privacy Policy', 'open-policy'],
  ])('reports a tap on %s', async (label, event) => {
    const card = mountCard()
    await card
      .findAll('button')
      .find((button) => button.text() === label)!
      .trigger('click')
    expect(Object.keys(card.emitted()).filter((name) => name !== 'click')).toEqual([event])
  })
})
