import { browserViewport } from '@numen/ui'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import AnswerCard from './AnswerCard.vue'

const mountCard = (props: Partial<InstanceType<typeof AnswerCard>['$props']> = {}) =>
  mount(AnswerCard, {
    props: {
      title: 'Numen',
      text: 'Added a row to **Seeds**',
      ...props,
    },
  })

const pointer = (clientY: number) => ({ clientY, button: 0 })

function mountAtLimit(roomHeight = 800, sheetHeight = 400) {
  vi.spyOn(browserViewport, 'watchFreeSpace').mockImplementation((report) => {
    report({ width: 320, height: roomHeight })
    return vi.fn()
  })
  vi.spyOn(browserViewport, 'watchWhole').mockImplementation((_sheet, report) => {
    report({ width: 320, height: sheetHeight })
    return vi.fn()
  })
  return mountCard({ text: 'Peas go out in March. '.repeat(40) })
}

function pressHandle(card: ReturnType<typeof mountCard>, height = 400) {
  const sheet = card.get('.answer-card__sheet').element
  vi.spyOn(sheet, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 320, height))
  const handle = card.get('.answer-card__handle').element
  const press = { pointerId: 1, isPrimary: true }
  handle.dispatchEvent(new PointerEvent('pointerdown', { ...press, clientY: 100 }))
  return async (type: string, clientY: number) => {
    window.dispatchEvent(new PointerEvent(type, { ...press, clientY }))
    await nextTick()
  }
}

describe('an answer card', () => {
  afterEach(() => vi.restoreAllMocks())

  it('is a status region for screen readers', () => {
    expect(mountCard().attributes('role')).toBe('status')
  })

  it('draws the Markdown of the answer', () => {
    const text = mountCard({ text: '**Peas** go out:\n\n- in March\n\n> under a cover' })
    expect(text.get('strong').text()).toBe('Peas')
    expect(text.get('li').text()).toBe('in March')
    expect(text.get('blockquote').text()).toBe('under a cover')
  })

  it('draws an unfinished mark of the arriving text as finished, and the finished text as it is', async () => {
    const card = mountCard({ text: '- **Support', isRunning: true })
    expect(card.get('li').text()).toBe('Support')
    expect(card.get('strong').text()).toBe('Support')
    await card.setProps({ isRunning: false })
    expect(card.get('li').text()).toBe('**Support')
  })

  it('keeps the card open on a tap on the text', async () => {
    const card = mountCard()
    await card.get('strong').trigger('click')
    expect(card.emitted('open')).toBeUndefined()
  })

  it('follows a link in the text and does not open', async () => {
    const card = mountCard({
      text: 'See [[Seeds]]',
      links: [{ raw: '[[Seeds]]', href: 'numen:Seeds.md', text: 'Seeds' }],
    })
    await card.get('a').trigger('click')
    expect(card.emitted('follow')?.[0]?.[0]).toBe('numen:Seeds.md')
    expect(card.emitted('open')).toBeUndefined()
  })

  it('shows the step the agent runs over the text so far while it works', () => {
    const card = mountCard({ text: 'Peas go', step: 'note write Seeds', isRunning: true })
    expect(card.text()).toContain('note write Seeds')
    expect(card.text()).toContain('Peas go')
    expect(card.text()).not.toContain('Numen')
  })

  it('shows the first words of the answer as they arrive', async () => {
    const card = mountCard({ text: '', step: 'note write Seeds', isRunning: true })
    const step = card.get('.answer-card__step').element
    expect(card.find('.answer-card__handle').exists()).toBe(false)
    expect(card.find('button').exists()).toBe(false)
    await card.setProps({ text: 'Added' })
    expect(card.get('.answer-card__step').element).toBe(step)
    expect(card.find('.answer-card__handle').exists()).toBe(false)
    expect(card.text()).toContain('Added')
  })

  it('keeps the conversation while the next reply is empty', async () => {
    const card = mount(AnswerCard, {
      props: { title: 'Numen', text: '', isRunning: true },
      slots: { before: '<p>Peas</p><p>When?</p>' },
    })
    expect(card.text()).toContain('PeasWhen?')
    await card.setProps({ text: 'In March' })
    expect(card.text()).toContain('PeasWhen?In March')
  })

  it('hides the step once the agent is done', () => {
    const card = mountCard({ step: 'note write Seeds' })
    expect(card.text()).toContain('Added a row to Seeds')
    expect(card.text()).not.toContain('note write Seeds')
  })

  it('keeps the handle while the answer arrives at the height limit', async () => {
    const card = mountAtLimit()
    await card.setProps({ isRunning: true })
    const handle = card.get('.answer-card__handle')
    await card.setProps({ text: 'A longer answer '.repeat(60), isRunning: false })
    expect(card.get('.answer-card__handle').element).toBe(handle.element)
  })

  it('shows the resize handle within one pixel of half the available height', async () => {
    const card = mountAtLimit(800, 399)
    await nextTick()
    expect(card.find('.answer-card__handle').exists()).toBe(true)
  })

  it.each([
    [0, 0],
    [800, 398],
  ])('hides the handle with room %i and sheet %i', async (room, height) => {
    const card = mountAtLimit(room, height)
    await nextTick()
    expect(card.find('.answer-card__handle').exists()).toBe(false)
  })

  it('follows the pointer up, keeps the chosen height and returns to the original limit', async () => {
    const card = mountAtLimit()
    await nextTick()
    const sheet = card.get('.answer-card__sheet')
    expect(sheet.attributes('style') ?? '').not.toContain('block-size')
    const raise = pressHandle(card)
    await raise('pointermove', 0)
    expect(sheet.attributes('style')).toContain('block-size: 500px')
    expect(card.classes()).toContain('answer-card--moving')
    await raise('pointerup', 0)
    expect(sheet.attributes('style')).toContain('block-size: 500px')
    expect(card.classes()).not.toContain('answer-card--moving')

    const lower = pressHandle(card, 500)
    await lower('pointermove', 200)
    await lower('pointerup', 200)
    expect(sheet.attributes('style') ?? '').not.toContain('block-size')
    expect(card.emitted('dismiss')).toBeUndefined()
  })

  it('dismisses on release at the threshold after a shorter move', async () => {
    const card = mountAtLimit()
    await nextTick()
    const drag = pressHandle(card)
    await drag('pointermove', 120)
    await drag('pointerup', 148)
    expect(card.emitted('dismiss')).toHaveLength(1)
    expect(card.get('.answer-card__sheet').attributes('style')).toContain('block-size: 376px')
  })

  it.each([
    [2, true, 400],
    [0, false, 400],
    [0, true, 0],
  ] as const)(
    'ignores a press with button %i, primary %s and height %i',
    async (button, isPrimary, height) => {
      const card = mountAtLimit()
      await nextTick()
      const sheet = card.get('.answer-card__sheet').element
      vi.spyOn(sheet, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 320, height))
      const press = { pointerId: 1, isPrimary, button }
      card
        .get('.answer-card__handle')
        .element.dispatchEvent(new PointerEvent('pointerdown', { ...press, clientY: 100 }))
      window.dispatchEvent(new PointerEvent('pointermove', { ...press, clientY: 200 }))
      window.dispatchEvent(new PointerEvent('pointerup', { ...press, clientY: 200 }))
      await nextTick()
      expect(card.emitted('dismiss')).toBeUndefined()
    },
  )

  it('dismisses once at the swipe threshold while the pointer is still down', async () => {
    const card = mountAtLimit()
    await nextTick()
    const drag = pressHandle(card)
    await drag('pointermove', 147)
    expect(card.get('.answer-card__sheet').attributes('style')).toContain('block-size: 376.5px')
    expect(card.emitted('dismiss')).toBeUndefined()
    await drag('pointermove', 148)
    expect(card.emitted('dismiss')).toHaveLength(1)
    await drag('pointerup', 160)
    expect(card.emitted('dismiss')).toHaveLength(1)
  })

  it('stays on a short move and on a scroll of its text', async () => {
    const card = mountAtLimit()
    await card.setProps({ text: '**Peas** go out in March. '.repeat(40) })
    const drag = pressHandle(card)
    await drag('pointermove', 140)
    await drag('pointerup', 140)
    await card.get('strong').trigger('pointerdown', pointer(100))
    await card.get('strong').trigger('pointerup', pointer(140))
    expect(card.emitted('dismiss')).toBeUndefined()
  })

  it('shows its actions as buttons and reports the pressed one without opening', async () => {
    const card = mountCard({
      actions: [
        { id: 'undo', text: 'Undo' },
        { id: 'ok', text: 'OK', isMain: true },
      ],
    })
    const buttons = card.findAll('.answer-card__actions button')
    expect(buttons.map((button) => button.text())).toEqual(['Undo', 'OK'])
    for (const button of buttons) await button.trigger('click')
    expect(card.emitted('act')).toEqual([['undo'], ['ok']])
    expect(card.emitted('open')).toBeUndefined()
  })

  it('has the resize handle without actions at the height limit', async () => {
    const card = mountAtLimit()
    await nextTick()
    expect(card.get('[role="separator"]').attributes('aria-label')).toBe('Numen')
    expect(card.find('button').exists()).toBe(false)
  })
})
