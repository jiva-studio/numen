import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ReminderCard from './ReminderCard.vue'

const mountCard = () =>
  mount(ReminderCard, {
    props: {
      title: 'Back up your identity',
      text: 'Your identity is kept only on this phone.',
      actionLabel: 'Back up',
      closeLabel: 'Close',
    },
  })

describe('a reminder card', () => {
  it('is a region named by its title, with its text', () => {
    const card = mountCard()

    expect(card.attributes('aria-label')).toBe('Back up your identity')
    expect(card.text()).toContain('Back up your identity')
    expect(card.text()).toContain('Your identity is kept only on this phone.')
  })

  it('asks for the action on its button and does not close', async () => {
    const card = mountCard()

    await card.get('.reminder-card__action').trigger('click')

    expect(card.emitted('act')).toHaveLength(1)
    expect(card.emitted('close')).toBeUndefined()
  })

  it('closes on Close without the action', async () => {
    const card = mountCard()

    await card.get('button[aria-label="Close"]').trigger('click')

    expect(card.emitted('close')).toHaveLength(1)
    expect(card.emitted('act')).toBeUndefined()
  })
})
