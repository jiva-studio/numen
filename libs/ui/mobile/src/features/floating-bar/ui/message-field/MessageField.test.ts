import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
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

  it('closes and empties on Escape', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    await field.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(field.emitted('update:modelValue')).toEqual([['']])
  })

  it('closes on its close button', async () => {
    const { field } = createMessageField({ open: true })
    await field.get('.message-field__close').trigger('click')
    expect(field.emitted('update:open')).toEqual([[false]])
  })
})

describe('a pinned field', () => {
  it('is open without being opened and has no close button', () => {
    const { field } = createMessageField({ isPinned: true })
    expect(field.get('.message-field__box').attributes('inert')).toBeUndefined()
    expect(field.find('.message-field__close').exists()).toBe(false)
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
    expect(field.get('.message-field__close').attributes('aria-label')).toBe('Cancel recording')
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

  it('marks the close button near the cancel distance and emits cancel past it', async () => {
    const { field, manual, agent } = createMessageField()
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({ open: true })
    await agent().trigger('pointermove', { clientX: 200 })
    expect(field.get('.message-field__close').classes()).toContain('message-field__close--near')
    await agent().trigger('pointermove', { clientX: 150 })
    expect(field.emitted('record')).toEqual([['start'], ['cancel']])
  })

  it('keeps focus out of the field opened by a hold, so no keyboard opens', async () => {
    const { field, manual, agent } = createMessageField()
    await agent().trigger('pointerdown', down)
    manual.fire()
    await field.setProps({ open: true })
    expect(document.activeElement).not.toBe(field.get('textarea').element)
  })
})
