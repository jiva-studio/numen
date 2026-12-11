/**
 * What an island card draws: its title in a header over the body, and the header's own slot only where one is given.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { h } from 'vue'
import CardAction from './CardAction.vue'
import IslandCard from './IslandCard.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the island card', () => {
  it('names itself in a header above the body', () => {
    const card = mount(IslandCard, {
      props: { title: 'Below a node' },
      slots: { default: '<ul><li>row</li></ul>' },
    })

    expect(card.get('header h3').text()).toBe('Below a node')
    expect(card.get('.island-card__body').text()).toBe('row')
    expect(card.find('header').element.nextElementSibling).toBe(
      card.get('.island-card__body').element,
    )
  })

  it('draws the aside of the header only where one is given', () => {
    const plain = mount(IslandCard, { props: { title: 't' } })
    const aside = mount(IslandCard, {
      props: { title: 't' },
      slots: { aside: '<button>Reset</button>' },
    })

    expect(plain.find('header button').exists()).toBe(false)
    expect(aside.get('header button').text()).toBe('Reset')
  })

  it('focuses the primary action in the header when focusPrimary is called', () => {
    const card = mount(IslandCard, {
      attachTo: document.body,
      props: { title: 'Ignored folders' },
      slots: {
        aside: () => [
          h(CardAction, { label: 'Reset' }),
          h(CardAction, { label: 'Add', isPrimary: true }),
        ],
      },
    })

    card.vm.focusPrimary()

    expect(document.activeElement).toBe(card.get('button[aria-label="Add"]').element)
    card.unmount()
  })

  it('leaves focus unchanged when focusPrimary is called without a primary action', () => {
    const card = mount(IslandCard, {
      attachTo: document.body,
      props: { title: 'Plain' },
      slots: {
        aside: () => [h(CardAction, { label: 'Reset' })],
      },
    })

    const before = document.activeElement
    card.vm.focusPrimary()

    expect(document.activeElement).toBe(before)
    card.unmount()
  })
})
