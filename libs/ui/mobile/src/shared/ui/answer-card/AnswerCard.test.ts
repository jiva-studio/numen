import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AnswerCard from './AnswerCard.vue'

const mountCard = (props: Partial<InstanceType<typeof AnswerCard>['$props']> = {}) =>
  mount(AnswerCard, {
    props: { text: 'Added a row to Seeds', openLabel: 'Open the chat', ...props },
  })

const pointer = (clientY: number) => ({ clientY, button: 0 })

describe('an answer card', () => {
  it('is told to a screen reader as it arrives', () => {
    expect(mountCard().attributes('role')).toBe('status')
  })

  it('opens the answer on a tap of its text', async () => {
    const card = mountCard()
    await card.get('.answer-card__text').trigger('click')
    expect(card.emitted('open')).toHaveLength(1)
  })

  it('names what a tap opens', () => {
    expect(mountCard().get('.answer-card__text').attributes('aria-label')).toBe(
      'Open the chat: Added a row to Seeds',
    )
  })

  it('acts on its action', async () => {
    const card = mountCard({ actionLabel: 'Undo' })
    await card.get('.answer-card__action').trigger('click')
    expect(card.emitted('act')).toHaveLength(1)
    expect(card.emitted('open')).toBeUndefined()
  })

  it('has no action when it is given none', () => {
    expect(mountCard().find('.answer-card__action').exists()).toBe(false)
  })

  it('goes away on a swipe down and does not open', async () => {
    const card = mountCard()
    await card.trigger('pointerdown', pointer(100))
    await card.trigger('pointerup', pointer(140))
    await card.get('.answer-card__text').trigger('click')
    expect(card.emitted('dismiss')).toHaveLength(1)
    expect(card.emitted('open')).toBeUndefined()
  })

  it('stays on a short move', async () => {
    const card = mountCard()
    await card.trigger('pointerdown', pointer(100))
    await card.trigger('pointerup', pointer(110))
    expect(card.emitted('dismiss')).toBeUndefined()
  })
})
