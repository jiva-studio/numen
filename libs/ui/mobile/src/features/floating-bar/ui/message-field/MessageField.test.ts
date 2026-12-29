import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import { BAR_WORDS } from '../../fixtures/words'
import DictationPreview from './DictationPreview.vue'
import DictationWaves from './DictationWaves.vue'
import MessageField from './MessageField.vue'

const IDLE = { isRecording: false, isFinishing: false }
const RECORDING = { ...IDLE, isRecording: true }
const FINISHING = { ...IDLE, isFinishing: true }

const createMessageField = (props: Record<string, unknown> = {}) => {
  const onRecord = vi.fn()
  const field = mount(MessageField, {
    props: {
      dictation: IDLE,
      words: BAR_WORDS.message,
      onRecord,
      'onUpdate:open': (open: boolean) => field.setProps({ open }),
      'onUpdate:modelValue': (modelValue: string) => field.setProps({ modelValue }),
      ...props,
    },
    attachTo: document.body,
  })
  const agent = () => field.get('.message-field__agent')
  const getButton = (name: string) => field.get(`button[aria-label="${name}"]`)
  const hasButton = (name: string) => field.find(`button[aria-label="${name}"]`).exists()
  const hear = (draft: string, start = 0) =>
    field.setProps({
      modelValue: draft,
      dictation: { ...RECORDING, recognition: { draft, start } },
    })
  return { field, agent, getButton, hasButton, hear, onRecord }
}

const swipeDown = async (target: { trigger(event: string, init: object): Promise<void> }) => {
  await target.trigger('pointerdown', { clientY: 100, pointerType: 'touch' })
  await target.trigger('pointerup', { clientY: 140 })
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the agent button at rest', () => {
  it('asks for a message and keeps the field out of reach', () => {
    const { field, agent } = createMessageField()
    expect(agent().attributes('aria-label')).toBe('Ask')
    expect(field.get('.message-field__box').attributes('inert')).toBeDefined()
  })

  it('opens the field on a tap, with the focus out of it and no dictation started', async () => {
    const { field, agent, onRecord } = createMessageField()
    await agent().trigger('click')
    expect(field.get('.message-field__box').attributes('inert')).toBeUndefined()
    expect(document.activeElement).not.toBe(field.get('textarea').element)
    expect(onRecord).not.toHaveBeenCalled()
  })
})

describe('an open field', () => {
  it('sends its words on a tap of the agent button', async () => {
    const { field, getButton } = createMessageField({ open: true, modelValue: 'peas in March' })
    await getButton('Send').trigger('click')
    expect(field.emitted('send')).toEqual([['peas in March']])
  })

  it('closes on Escape and keeps its words', async () => {
    const { field, onRecord } = createMessageField({ open: true, modelValue: 'peas' })
    await field.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(field.emitted('update:modelValue')).toBeUndefined()
    expect(onRecord).not.toHaveBeenCalled()
  })

  it('closes on Escape while the focus is on its button', async () => {
    const { field, getButton } = createMessageField({ open: true })
    await getButton('Start dictation').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toEqual([[false]])
  })

  it('closes on a swipe down and keeps its words', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    await swipeDown(field.get('textarea'))
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(field.emitted('update:modelValue')).toBeUndefined()
  })

  it('follows the finger, and goes back when the touch is taken away', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    const text = field.get('textarea')
    const getProgress = () => field.element.style.getPropertyValue('--closing')
    await text.trigger('pointerdown', { clientY: 100, pointerType: 'touch' })
    await text.trigger('pointermove', { clientY: 118 })
    expect(Number(getProgress())).toBeCloseTo(0.25)
    await text.trigger('pointercancel')
    expect(getProgress()).toBe('')
    expect(field.emitted('update:open')).toBeUndefined()
  })

  it('stays open when a mouse is dragged over its text', async () => {
    const { field } = createMessageField({ open: true, modelValue: 'peas' })
    const text = field.get('textarea')
    await text.trigger('pointerdown', { clientY: 100, pointerType: 'mouse' })
    await text.trigger('pointerup', { clientY: 140 })
    expect(field.emitted('update:open')).toBeUndefined()
  })
})

describe('a closed field', () => {
  it('leaves Escape to the screen', async () => {
    const { field, agent } = createMessageField()
    const escape = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    agent().element.dispatchEvent(escape)
    expect(escape.defaultPrevented).toBe(false)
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

describe('a dictation', () => {
  it('starts with one tap on the microphone and ends with the next', async () => {
    const { field, getButton, hasButton, onRecord } = createMessageField({ open: true })
    await getButton('Start dictation').trigger('click')
    expect(onRecord.mock.calls).toEqual([['start']])

    await field.setProps({ dictation: RECORDING })
    expect(hasButton('Start dictation')).toBe(false)
    await getButton('Stop dictation').trigger('click')
    expect(onRecord.mock.calls).toEqual([['start'], ['stop']])
    expect(field.emitted('update:open')).toBeUndefined()
  })

  it('is announced to a screen reader, and shown by waves in place of the placeholder', async () => {
    const { field } = createMessageField({ open: true })
    const isTold = () => field.get('[role="status"]').text()
    expect(field.get('textarea').attributes('placeholder')).toBe('Ask anything')
    expect(isTold()).toBe('')
    expect(field.findComponent(DictationWaves).exists()).toBe(false)

    await field.setProps({ dictation: RECORDING })
    expect(field.get('textarea').attributes('placeholder')).toBe('')
    expect(isTold()).toBe('Listening…')
    expect(field.get('[role="status"]').element.closest('[inert], [aria-hidden]')).toBeNull()
    expect(field.findComponent(DictationWaves).exists()).toBe(true)

    await field.setProps({ dictation: IDLE })
    expect(isTold()).toBe('')
    expect(field.findComponent(DictationWaves).exists()).toBe(false)
  })

  it('moves its waves with the loudness it is given', () => {
    let level = 0.2
    const { field } = createMessageField({
      open: true,
      dictation: { ...RECORDING, getLevel: () => level },
    })
    const { getLevel } = field.getComponent(DictationWaves).props() as { getLevel?: () => number }
    expect(getLevel?.()).toBe(0.2)
    level = 0.7
    expect(getLevel?.()).toBe(0.7)
  })

  it('keeps the words heard before the stop and sends them with the next tap', async () => {
    const { field, getButton, hear } = createMessageField({ open: true, dictation: RECORDING })
    await hear('Buy tomatoes')
    await getButton('Stop dictation').trigger('click')
    await field.setProps({ dictation: FINISHING })
    expect(field.get('textarea').attributes('readonly')).toBeDefined()
    expect(field.get('textarea').attributes('aria-busy')).toBe('true')
    expect(field.get('[role="status"]').text()).toBe('')
    expect(field.get('.message-field__agent').attributes('disabled')).toBeDefined()

    await field.setProps({ dictation: IDLE })
    expect(field.get('textarea').attributes('readonly')).toBeUndefined()
    await getButton('Send').trigger('click')
    expect(field.emitted('send')).toEqual([['Buy tomatoes']])
  })

  it('can go on from the microphone next to Send', async () => {
    const { field, getButton, hasButton, onRecord } = createMessageField({
      open: true,
      modelValue: 'Buy tomatoes',
    })
    expect(hasButton('Send')).toBe(true)
    await getButton('Start dictation').trigger('click')
    expect(onRecord.mock.calls).toEqual([['start']])
    expect(field.emitted('send')).toBeUndefined()

    await field.setProps({ dictation: RECORDING })
    expect(hasButton('Start dictation')).toBe(false)
  })

  it('offers one microphone in an empty field and none in a closed one', () => {
    const getLabels = (props: Record<string, unknown>) =>
      createMessageField(props)
        .field.findAll('button')
        .map((button) => button.attributes('aria-label'))
    expect(getLabels({ open: true })).toEqual(['Back', 'Start dictation'])
    expect(getLabels({ open: false, modelValue: 'peas' })).toEqual(['Ask'])
  })

  it('can be started again after it ended', async () => {
    const { field, getButton, onRecord } = createMessageField({ open: true, dictation: RECORDING })
    await field.setProps({ dictation: IDLE })
    expect(field.findComponent(DictationWaves).exists()).toBe(false)
    await getButton('Start dictation').trigger('click')
    expect(onRecord.mock.calls).toEqual([['start']])
  })
})

describe('Back in the field', () => {
  it('closes a field of one line, keeps the draft and gives the focus to the agent button', async () => {
    const { field, agent, getButton, hasButton } = createMessageField({
      open: true,
      modelValue: 'peas',
    })
    await getButton('Back').trigger('click')
    expect(field.props('open')).toBe(false)
    expect(field.props('modelValue')).toBe('peas')
    expect(document.activeElement).toBe(agent().element)
    expect(hasButton('Back')).toBe(false)
  })

  it('is not offered in a pinned field', () => {
    expect(createMessageField({ isPinned: true }).hasButton('Back')).toBe(false)
  })

  it('gives its place to the button of the lead slot', () => {
    const field = mount(MessageField, {
      props: { open: true, words: BAR_WORDS.message },
      slots: { lead: '<button type="button" aria-label="Attach" />' },
    })
    expect(field.find('button[aria-label="Attach"]').exists()).toBe(true)
    expect(field.find('button[aria-label="Back"]').exists()).toBe(false)
  })
})

describe('a finger that holds a button', () => {
  const createHeldField = (props: Record<string, unknown> = {}) => {
    const manual = createManualTimer()
    const onRecord = vi.fn(async (step: string): Promise<void> => {
      await created.field.setProps({ dictation: step === 'start' ? RECORDING : FINISHING })
    })
    const created = createMessageField({ timer: manual.timer, onRecord, ...props })
    const holdDown = async (name: string) => {
      const button = created.getButton(name)
      await button.trigger('pointerdown', { button: 0, pointerId: 1 })
      manual.fire()
      await nextTick()
      return button.element
    }
    return { ...created, onRecord, holdDown }
  }

  const lift = async (target: Element) => {
    target.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1, bubbles: true }))
    await nextTick()
  }

  const click = async (target: Element) => {
    target.dispatchEvent(new MouseEvent('click', { detail: 1, bubbles: true }))
    await nextTick()
  }

  it('opens the field from the chat button without the focus and dictates while it is down', async () => {
    const { field, hear, holdDown, onRecord } = createHeldField()
    const button = await holdDown('Ask')
    expect(field.emitted('update:open')).toEqual([[true]])
    expect(document.activeElement).not.toBe(field.get('textarea').element)
    expect(button.getAttribute('aria-label')).toBe('Stop dictation')
    expect(button.isConnected).toBe(true)

    await hear('Buy tomatoes')
    await lift(button)
    await field.setProps({ dictation: IDLE })
    await click(button)
    expect(onRecord.mock.calls).toEqual([['start'], ['stop']])
    expect(field.emitted('send')).toBeUndefined()
    expect(field.emitted('update:open')).toEqual([[true]])
    expect(field.get('textarea').element.value).toBe('Buy tomatoes')
    expect(document.activeElement).not.toBe(field.get('textarea').element)
  })

  it('sends the words with the tap after the hold', async () => {
    const { field, getButton, hear, holdDown } = createHeldField({ open: true })
    const button = await holdDown('Start dictation')
    await hear('Buy tomatoes')
    await lift(button)
    await field.setProps({ dictation: IDLE })
    const send = getButton('Send')
    await send.trigger('pointerdown', { button: 0, pointerId: 1 })
    await lift(send.element)
    await click(send.element)
    expect(field.emitted('send')).toEqual([['Buy tomatoes']])
  })

  it('dictates from the microphone next to Send, which disappears during the hold', async () => {
    const { field, holdDown, onRecord } = createHeldField({ open: true, modelValue: 'peas' })
    const microphone = await holdDown('Start dictation')
    expect(onRecord.mock.calls).toEqual([['start']])
    expect(microphone.isConnected).toBe(false)
    await lift(field.get('.message-field__waves').element)
    expect(onRecord.mock.calls).toEqual([['start'], ['stop']])
    expect(field.emitted('send')).toBeUndefined()
    expect(field.emitted('update:open')).toBeUndefined()
  })

  it.each(['Send', 'Start dictation'])('opens no context menu on %s', (name) => {
    const { getButton } = createHeldField({ open: true, modelValue: 'peas' })
    const menu = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })
    getButton(name).element.dispatchEvent(menu)
    expect(menu.defaultPrevented).toBe(true)
  })
})

describe('a field closed while a dictation runs', () => {
  const createRecording = (props: Record<string, unknown> = {}) =>
    createMessageField({
      open: true,
      modelValue: 'Buy tomatoes',
      dictation: RECORDING,
      ...props,
    })

  it('ends the dictation when its owner closes it', async () => {
    const { field, onRecord } = createRecording()
    await field.setProps({ open: false })
    expect(onRecord.mock.calls).toEqual([['stop']])
    expect(field.get('textarea').element.value).toBe('Buy tomatoes')
  })

  it('closes and ends the dictation on a swipe down', async () => {
    const { field, onRecord } = createRecording()
    await swipeDown(field.get('textarea'))
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(onRecord.mock.calls).toEqual([['stop']])
  })

  it('closes and ends the dictation on Escape', async () => {
    const { field, onRecord } = createRecording()
    await field.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(onRecord.mock.calls).toEqual([['stop']])
  })

  it('closes and ends the dictation on Escape while the focus is on its button', async () => {
    const { field, getButton, onRecord } = createRecording()
    await getButton('Stop dictation').trigger('keydown', { key: 'Escape' })
    expect(field.emitted('update:open')).toEqual([[false]])
    expect(onRecord.mock.calls).toEqual([['stop']])
  })

  it('ends the dictation when it is no longer pinned', async () => {
    const { field, onRecord } = createRecording({ open: false, isPinned: true })
    await field.setProps({ isPinned: false })
    expect(onRecord.mock.calls).toEqual([['stop']])
  })

  it('ends the dictation when it is removed from the screen', () => {
    const { field, onRecord } = createRecording()
    field.unmount()
    expect(onRecord.mock.calls).toEqual([['stop']])
  })

  it('ends nothing when no dictation runs', async () => {
    const { field, onRecord } = createRecording({ dictation: IDLE })
    await field.setProps({ open: false })
    field.unmount()
    expect(onRecord).not.toHaveBeenCalled()
  })

  it('goes on in a pinned field, which Escape does not close', async () => {
    const { field, onRecord } = createRecording({ open: false, isPinned: true })
    await field.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(onRecord).not.toHaveBeenCalled()
  })
})

describe('the words of a dictation', () => {
  const getDrawnText = (field: ReturnType<typeof createMessageField>['field']) =>
    field.get('.dictation-preview').element.textContent

  it('are in the field at once, and drawn over it as a whole', async () => {
    const { field, hear } = createMessageField({ open: true, modelValue: 'Plan:' })
    const input = field.get('textarea')
    for (const draft of ['Plan: buy ripe', 'Plan: buy ripe peas', 'Plan: buy red pears']) {
      await hear(draft, 5)
      expect(input.element.value).toBe(draft)
      expect(getDrawnText(field)).toBe(draft)
    }
  })

  it('keep the elements of the letters that still appear when the next words arrive', async () => {
    const { field, hear } = createMessageField({ open: true })
    const listLetters = () =>
      field.findAll('.dictation-preview__letter').map(({ element }) => element)
    await hear('buy ripe')
    const letters = listLetters()
    await hear('buy ripe peas')
    expect(listLetters().slice(0, letters.length)).toEqual(letters)
    expect(letters.every(({ isConnected }) => isConnected)).toBe(true)
  })

  it('lines the faded words up with the field scrolled to its last line', async () => {
    const { field, hear } = createMessageField({ open: true, modelValue: 'Plan:' })
    const input = field.get('textarea').element
    const lineHeight = 24
    Object.defineProperty(input, 'scrollTop', {
      get: () => (input.value.split('\n').length - 1) * lineHeight,
    })
    await hear('Plan:\nbuy ripe\npeas', 5)
    expect(field.getComponent(DictationPreview).props('scrollTop')).toBe(2 * lineHeight)
  })

  it('keeps the fade when the stream closes on the final draft', async () => {
    const { field, hear } = createMessageField({ open: true })
    await hear('Buy peas')
    await field.setProps({
      dictation: { ...FINISHING, recognition: { draft: 'Buy peas', start: 0 } },
    })
    expect(field.find('.dictation-preview').exists()).toBe(true)
    const letters = field.findAll('.dictation-preview__letter')
    await letters[0]!.trigger('animationend')
    expect(field.find('.dictation-preview').exists()).toBe(true)
    await letters.at(-1)!.trigger('animationend')
    expect(field.find('.dictation-preview').exists()).toBe(false)
    expect(field.get('textarea').element.value).toBe('Buy peas')
  })

  it('appear one letter after another', async () => {
    const { field, hear } = createMessageField({ open: true })
    await hear('peas')
    const letters = field.findAll('.dictation-preview__letter')
    expect(letters.map((letter) => letter.text())).toEqual(['p', 'e', 'a', 's'])
    expect(letters.map((letter) => letter.attributes('style'))).toEqual(
      ['0ms', '60ms', '120ms', '180ms'].map((delay) => `animation-delay: ${delay};`),
    )
  })
})

describe('Clear', () => {
  const createWideField = async () => {
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(100)
    vi.spyOn(window, 'getComputedStyle').mockReturnValue({
      lineHeight: '24px',
    } as CSSStyleDeclaration)
    const created = createMessageField({ open: true, modelValue: 'peas and beans' })
    await flushPromises()
    vi.restoreAllMocks()
    await created.field.get('.clear-button').trigger('click', { detail: 1 })
    return created
  }

  it('empties the field at once, while its text is still drawn', async () => {
    const { field } = await createWideField()
    expect(field.emitted('update:modelValue')).toEqual([['']])
    expect(field.get('textarea').element.value).toBe('')
    const text = field.get('.cleared-text')
    expect(text.text()).toBe('peas and beans')
    expect(text.attributes('aria-hidden')).toBe('true')
  })

  it('drops the text once the field has shrunk', async () => {
    const { field } = await createWideField()
    await field.get('.cleared-text__still').trigger('animationend')
    expect(field.find('.cleared-text').exists()).toBe(true)
    await field.get('.cleared-text__box').trigger('animationend')
    expect(field.find('.cleared-text').exists()).toBe(false)
  })
})
