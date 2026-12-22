import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import DictationPreview from './DictationPreview.vue'
import MessageField from './MessageField.vue'

const createMessageField = (props: Record<string, unknown> = {}) => {
  const manual = createManualTimer()
  const field = mount(MessageField, {
    props: { timer: manual.timer, ...props },
    attachTo: document.body,
  })
  const agent = () => field.get('.message-field__agent')
  return { field, manual, agent }
}

const down = { clientX: 300, button: 0, pointerId: 1 }

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the agent button at rest', () => {
  it('asks for a message and keeps the field out of reach', () => {
    const { field, agent } = createMessageField()
    expect(agent().attributes('aria-label')).toBe('Write a message; hold to talk')
    expect(field.get('.message-field__box').attributes('inert')).toBeDefined()
  })

  it('opens the field on a tap', async () => {
    const { field, agent } = createMessageField()
    await agent().trigger('pointerdown', down)
    await agent().trigger('pointerup')
    await agent().trigger('click')
    expect(field.emitted('update:open')).toEqual([[true]])
  })

  it('opens the field on a key press as well', async () => {
    const { field, agent } = createMessageField()
    await agent().trigger('keydown', { key: 'Enter' })
    await agent().trigger('click')
    expect(field.emitted('update:open')).toEqual([[true]])
  })
})

describe('an open field', () => {
  it('takes focus when it opens', async () => {
    const { field } = createMessageField()
    await field.setProps({ open: true })
    expect(document.activeElement).toBe(field.get('textarea').element)
  })

  it('sends its words on a tap of the agent button', async () => {
    const { field, agent } = createMessageField({ open: true, modelValue: 'peas in March' })
    expect(agent().attributes('aria-label')).toBe('Send; hold to talk')
    await agent().trigger('click')
    expect(field.emitted('send')).toEqual([['peas in March']])
  })

  it('closes on Escape and keeps its words', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    await field.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(field.emitted('update:modelValue')).toBeUndefined()
  })

  it('closes on a swipe down and keeps its words', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    const text = field.get('textarea')
    await text.trigger('pointerdown', { clientY: 100, pointerType: 'touch' })
    await text.trigger('pointerup', { clientY: 140 })
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(field.emitted('update:modelValue')).toBeUndefined()
  })

  it('stays open when a mouse is dragged over its text', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    const text = field.get('textarea')
    await text.trigger('pointerdown', { clientY: 100, pointerType: 'mouse' })
    await text.trigger('pointerup', { clientY: 140 })
    expect(field.emitted('update:open')).toBeUndefined()
  })
})

describe('a pinned field', () => {
  it('is open without being opened', () => {
    const { field } = createMessageField({ isPinned: true })
    expect(field.get('.message-field__box').attributes('inert')).toBeUndefined()
  })

  it('stays open on Escape', async () => {
    const { field } = createMessageField({ isPinned: true, modelValue: 'peas' })
    await field.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toBeUndefined()
  })
})

describe('a hold of the agent button', () => {
  it('emits start on a hold, shows the listening placeholder, and emits stop on pointerup', async () => {
    const { field, manual, agent } = createMessageField()
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({ open: true })
    expect(field.emitted('record')).toEqual([['start']])
    expect(field.get('textarea').attributes('placeholder')).toBe('Listening…')
    expect(field.get('textarea').attributes('readonly')).toBeDefined()
    await agent().trigger('pointerup')
    expect(field.emitted('record')).toEqual([['start'], ['stop']])
  })

  it('keeps the field open for the final text after release', async () => {
    const { field, manual, agent } = createMessageField({
      dictation: { error: null, isFinishing: false },
    })
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({ open: true })
    await agent().trigger('pointerup')
    expect(field.emitted('record')).toEqual([['start'], ['stop']])
    expect(field.emitted('update:open')).toEqual([[true]])

    await field.setProps({ modelValue: 'Buy tomatoes' })
    expect(field.get('textarea').element.value).toBe('Buy tomatoes')
    expect(field.get('.message-field__box').attributes('inert')).toBeUndefined()
  })

  it('keeps the draft available and fades each new or revised recognition word', async () => {
    const { field, manual, agent } = createMessageField({
      open: true,
      modelValue: 'Plan:',
      dictation: { error: null, isFinishing: false },
    })
    const input = field.get('textarea')
    const suffix = '.dictation-preview__word'
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({
      modelValue: 'Plan: buy ripe',
      dictation: {
        error: null,
        isFinishing: false,
        recognition: { draft: 'Plan: buy ripe', start: 5 },
      },
    })
    expect(input.element.value).toBe('Plan: buy ripe')
    expect(field.findAll(suffix).map((word) => word.text())).toEqual(['buy', 'ripe'])
    expect(field.get('.dictation-preview').element.textContent).toBe(input.element.value)

    await field.setProps({
      modelValue: 'Plan: buy ripe peas',
      dictation: {
        error: null,
        isFinishing: false,
        recognition: { draft: 'Plan: buy ripe peas', start: 5 },
      },
    })
    expect(input.element.value).toBe('Plan: buy ripe peas')
    expect(field.get(suffix).text()).toBe('peas')
    expect(field.get('.dictation-preview').element.textContent).toBe(input.element.value)

    await field.setProps({
      modelValue: 'Plan: buy ripe pears',
      dictation: {
        error: null,
        isFinishing: false,
        recognition: { draft: 'Plan: buy ripe pears', start: 5 },
      },
    })
    expect(input.element.value).toBe('Plan: buy ripe pears')
    expect(field.get(suffix).text()).toBe('pears')
  })

  it('lines the faded words up with the field scrolled to its last line', async () => {
    const { field, manual, agent } = createMessageField({
      open: true,
      modelValue: 'Plan:',
      dictation: { error: null, isFinishing: false },
    })
    const input = field.get('textarea').element
    const lineHeight = 24
    Object.defineProperty(input, 'scrollTop', {
      get: () => (input.value.split('\n').length - 1) * lineHeight,
    })
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({
      modelValue: 'Plan:\nbuy ripe\npeas',
      dictation: {
        error: null,
        isFinishing: false,
        recognition: { draft: 'Plan:\nbuy ripe\npeas', start: 5 },
      },
    })
    expect(field.getComponent(DictationPreview).props('scrollTop')).toBe(2 * lineHeight)
  })

  it('keeps the fade when the stream closes on the final draft', async () => {
    const { field, manual, agent } = createMessageField({ open: true })
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({
      modelValue: 'Buy peas',
      dictation: { error: null, isFinishing: false, recognition: { draft: 'Buy peas', start: 0 } },
    })
    expect(field.find('.dictation-preview').exists()).toBe(true)
    await agent().trigger('pointerup')
    expect(field.find('.dictation-preview').exists()).toBe(true)
    const letters = field.findAll('.dictation-preview__letter')
    await letters[0]!.trigger('animationend')
    expect(field.find('.dictation-preview').exists()).toBe(true)
    await letters.at(-1)!.trigger('animationend')
    expect(field.find('.dictation-preview').exists()).toBe(false)
    expect(field.get('textarea').element.value).toBe('Buy peas')
  })

  it('shows the letters of a word one after another', async () => {
    const { field, manual, agent } = createMessageField({ open: true })
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({
      modelValue: 'peas',
      dictation: { error: null, isFinishing: false, recognition: { draft: 'peas', start: 0 } },
    })
    const letters = field.findAll('.dictation-preview__letter')
    expect(letters.map((letter) => letter.text())).toEqual(['p', 'e', 'a', 's'])
    expect(letters.map((letter) => letter.attributes('style'))).toEqual(
      ['0ms', '30ms', '60ms', '90ms'].map((delay) => `animation-delay: ${delay};`),
    )
  })

  it('keeps focus out of the field opened by a hold, so no keyboard opens', async () => {
    const { field, manual, agent } = createMessageField()
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({ open: true })
    expect(document.activeElement).not.toBe(field.get('textarea').element)
  })
})
