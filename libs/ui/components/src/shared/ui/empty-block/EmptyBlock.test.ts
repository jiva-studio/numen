/**
 * What a card says when it has nothing to list.
 */
import { mount } from '@vue/test-utils'
import { CloudOff } from '@lucide/vue'
import { describe, expect, it } from 'vitest'
import EmptyBlock from './EmptyBlock.vue'

describe('the empty block of a card', () => {
  it('says its title under a decorative icon', () => {
    const view = mount(EmptyBlock, { props: { icon: CloudOff, title: 'Nothing here yet' } })

    expect(view.get('h3').text()).toBe('Nothing here yet')
    expect(view.get('svg').attributes('aria-hidden')).toBe('true')
  })

  it('says its text only where one is given', () => {
    const plain = mount(EmptyBlock, { props: { icon: CloudOff, title: 'Nothing' } })
    const blank = mount(EmptyBlock, { props: { icon: CloudOff, title: 'Nothing', text: '' } })
    const told = mount(EmptyBlock, {
      props: { icon: CloudOff, title: 'Nothing', text: 'Add a vault to begin.' },
    })

    expect(plain.find('p').exists()).toBe(false)
    expect(blank.find('p').exists()).toBe(false)
    expect(told.get('p').text()).toBe('Add a vault to begin.')
  })

  it('draws the action it is given below the text', () => {
    const view = mount(EmptyBlock, {
      props: { icon: CloudOff, title: 'Nothing', text: 'Add a vault to begin.' },
      slots: { default: '<button>Add a vault</button>' },
    })

    expect(view.get('button').text()).toBe('Add a vault')
    expect(view.text()).toBe('NothingAdd a vault to begin.Add a vault')
  })
})
