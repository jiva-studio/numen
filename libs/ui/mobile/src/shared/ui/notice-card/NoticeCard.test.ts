import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import NoticeCard from './NoticeCard.vue'

describe('a notice card', () => {
  it('is a status with its title and its text', () => {
    const card = mount(NoticeCard, { props: { title: 'No seeds', text: 'Check the shelf.' } })

    expect(card.attributes('role')).toBe('status')
    expect(card.text()).toContain('No seeds')
    expect(card.text()).toContain('Check the shelf.')
  })

  it('has nothing to press', () => {
    const card = mount(NoticeCard, { props: { title: 'No seeds', text: 'Check the shelf.' } })

    expect(card.find('button, a').exists()).toBe(false)
  })
})
