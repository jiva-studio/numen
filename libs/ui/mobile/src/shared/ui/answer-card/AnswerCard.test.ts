import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AnswerCard from './AnswerCard.vue'

const mountCard = (props: Partial<InstanceType<typeof AnswerCard>['$props']> = {}) =>
  mount(AnswerCard, {
    props: {
      text: 'Added a row to Seeds',
      openLabel: 'Open the chat',
      closeLabel: 'Close',
      ...props,
    },
  })

const pointer = (clientY: number) => ({ clientY, button: 0 })

describe('an answer card', () => {
  it('is a status region for screen readers', () => {
    expect(mountCard().attributes('role')).toBe('status')
  })

  it('opens the answer on a tap', async () => {
    const card = mountCard()
    await card.get('.answer-card__open').trigger('click')
    expect(card.emitted('open')).toHaveLength(1)
  })

  it('names what a tap opens', () => {
    expect(mountCard().get('.answer-card__open').attributes('aria-label')).toBe(
      'Open the chat: Added a row to Seeds',
    )
  })

  it('shows the step the agent runs and the text so far while it works, and names both', () => {
    const card = mountCard({ text: 'Peas go', step: 'note write Seeds', isRunning: true })
    expect(card.get('.answer-card__step').text()).toBe('note write Seeds')
    expect(card.get('.answer-card__reply').text()).toBe('Peas go')
    expect(card.get('.answer-card__open').attributes('aria-label')).toBe(
      'Open the chat: note write Seeds — Peas go',
    )
  })

  it('shows no step once the agent is done', () => {
    const card = mountCard({ step: 'note write Seeds' })
    expect(card.find('.answer-card__step').exists()).toBe(false)
    expect(card.get('.answer-card__open').attributes('aria-label')).toBe(
      'Open the chat: Added a row to Seeds',
    )
  })

  it('goes away on Close and does not open', async () => {
    const card = mountCard()
    await card.get('button[aria-label="Close"]').trigger('click')
    expect(card.emitted('dismiss')).toHaveLength(1)
    expect(card.emitted('open')).toBeUndefined()
  })

  it('goes away on a swipe down and does not open', async () => {
    const card = mountCard()
    await card.trigger('pointerdown', pointer(100))
    await card.trigger('pointerup', pointer(140))
    await card.get('.answer-card__open').trigger('click')
    expect(card.emitted('dismiss')).toHaveLength(1)
    expect(card.emitted('open')).toBeUndefined()
  })

  it('stays on a short move', async () => {
    const card = mountCard()
    await card.trigger('pointerdown', pointer(100))
    await card.trigger('pointerup', pointer(110))
    expect(card.emitted('dismiss')).toBeUndefined()
  })

  it('offers its action by its label and acts on it without opening', async () => {
    const card = mountCard({ actionLabel: 'Undo' })
    const action = card.findAll('button').find((button) => button.text() === 'Undo')
    expect(action).toBeDefined()
    await action?.trigger('click')
    expect(card.emitted('act')).toHaveLength(1)
    expect(card.emitted('open')).toBeUndefined()
  })

  it('offers no action without a label', () => {
    expect(
      mountCard()
        .findAll('button')
        .map((button) => button.text()),
    ).not.toContain('Undo')
  })
})
