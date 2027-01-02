import { effectScope, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import type { AgentLock } from '../lib/agent'
import { useMessageField } from './useMessageField'

const createField = (text = '', isOpen = false, isPinned = false, lock: AgentLock = 'none') => {
  const manual = createManualTimer()
  const isRecording = ref(false)
  const isFinishing = ref(false)
  const ports = {
    timer: manual.timer,
    text: ref(text),
    isOpen: ref(isOpen),
    isPinned: () => isPinned,
    isRecording: () => isRecording.value,
    isFinishing: () => isFinishing.value,
    getLock: () => lock,
    reportLocked: vi.fn(),
    send: vi.fn(),
    record: vi.fn((step: 'start' | 'stop') => {
      isRecording.value = step === 'start'
      isFinishing.value = step === 'stop'
    }),
  }
  const scope = effectScope()
  const field = scope.run(() => useMessageField(ports))!
  return { ports, field, manual, scope, isRecording, isFinishing }
}

type Press = ReturnType<typeof createField>['field']['agentPress']

const tap = (press: Press) => press.onClick(new MouseEvent('click', { detail: 1 }))

const pressDown = (press: Press) =>
  press.onPointerDown(new PointerEvent('pointerdown', { pointerId: 1, button: 0 }))

const lift = (type: 'pointerup' | 'pointercancel' = 'pointerup') =>
  window.dispatchEvent(new PointerEvent(type, { pointerId: 1 }))

describe('a tap on the agent button', () => {
  it('opens a closed field and starts no dictation', () => {
    const { ports, field } = createField()
    expect(field.icon.value).toBe('chat')
    expect(field.tone.value).toBe('glass')
    tap(field.agentPress)
    expect(field.icon.value).toBe('microphone')
    expect(field.tone.value).toBe('accent')
    expect(ports.isOpen.value).toBe(true)
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.record).not.toHaveBeenCalled()
  })

  it('sends the trimmed words of an open field, empties it and closes it', () => {
    const { ports, field } = createField('  peas in March ', true)
    tap(field.agentPress)
    expect(ports.send).toHaveBeenCalledExactlyOnceWith('peas in March')
    expect(ports.record).not.toHaveBeenCalled()
    expect(ports.text.value).toBe('')
    expect(ports.isOpen.value).toBe(false)
  })

  it('keeps a pinned field open after sending', () => {
    const { ports, field } = createField('peas', false, true)
    tap(field.agentPress)
    expect(ports.send).toHaveBeenCalledWith('peas')
    expect(field.state.value.isOpen).toBe(true)
    expect(ports.text.value).toBe('')
  })

  it('leaves an open pinned field open after sending', () => {
    const { ports, field } = createField('peas', true, true)
    tap(field.agentPress)
    expect(ports.send).toHaveBeenCalledWith('peas')
    expect(ports.isOpen.value).toBe(true)
  })

  it('starts a dictation in an open field that holds only blanks', () => {
    const { ports, field } = createField('   ', true)
    tap(field.agentPress)
    expect(ports.record).toHaveBeenCalledExactlyOnceWith('start')
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.isOpen.value).toBe(true)
  })

  it('ends a running dictation, keeps the words heard and sends them only with the next tap', () => {
    const { ports, field, isFinishing } = createField('', true)
    tap(field.agentPress)
    ports.text.value = 'buy seeds'
    tap(field.agentPress)
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.text.value).toBe('buy seeds')
    expect(ports.isOpen.value).toBe(true)

    isFinishing.value = false
    tap(field.agentPress)
    expect(ports.send).toHaveBeenCalledExactlyOnceWith('buy seeds')
  })
})

describe('a finger that holds the agent button', () => {
  it('opens a closed field and dictates until it is lifted, and sends nothing', () => {
    const { ports, field, manual } = createField()
    pressDown(field.agentPress)
    expect(ports.isOpen.value).toBe(false)
    manual.fire()
    expect(ports.isOpen.value).toBe(true)
    expect(ports.record.mock.calls).toEqual([['start']])
    ports.text.value = 'buy seeds'
    lift()
    tap(field.agentPress)
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.isOpen.value).toBe(true)
    expect(ports.text.value).toBe('buy seeds')
  })

  it('goes on from the draft of a closed field', () => {
    const { ports, field, manual } = createField('peas')
    pressDown(field.agentPress)
    manual.fire()
    expect(ports.record.mock.calls).toEqual([['start']])
    expect(ports.text.value).toBe('peas')
  })

  it('dictates in a pinned field and leaves it as pinned only', () => {
    const { ports, field, manual } = createField('', false, true)
    pressDown(field.agentPress)
    manual.fire()
    lift()
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.isOpen.value).toBe(false)
  })

  it('stops the dictation and keeps the words when the system takes the touch away', () => {
    const { ports, field, manual } = createField('', true)
    pressDown(field.agentPress)
    manual.fire()
    ports.text.value = 'buy seeds'
    lift('pointercancel')
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.text.value).toBe('buy seeds')
    expect(ports.isOpen.value).toBe(true)
  })

  it('has only a tap where it sends, where it stops and while the final words arrive', () => {
    const sending = createField('peas', true)
    pressDown(sending.field.agentPress)
    expect(sending.manual.isWaiting).toBe(false)

    const stopping = createField('', true)
    stopping.isRecording.value = true
    pressDown(stopping.field.agentPress)
    expect(stopping.manual.isWaiting).toBe(false)

    const finishing = createField('', true)
    finishing.isFinishing.value = true
    pressDown(finishing.field.agentPress)
    pressDown(finishing.field.microphonePress)
    expect(finishing.manual.isWaiting).toBe(false)
  })

  it('stops the dictation once when the field closes under it', async () => {
    const { ports, field, manual } = createField('', true)
    pressDown(field.agentPress)
    manual.fire()
    field.close()
    await nextTick()
    lift()
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.isOpen.value).toBe(false)
  })

  it('stops the dictation once when the field is removed', () => {
    const { ports, field, manual, scope } = createField('', true)
    pressDown(field.agentPress)
    manual.fire()
    scope.stop()
    lift()
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
  })

  it('stops only once when the closed field is removed', async () => {
    const { ports, field, scope, isRecording } = createField('', true)
    isRecording.value = true
    ports.record.mockImplementation(() => undefined)
    field.close()
    await nextTick()
    scope.stop()
    expect(ports.record).toHaveBeenCalledExactlyOnceWith('stop')
  })

  it('stops nothing when the dictation could not start', () => {
    const { ports, field, manual, isRecording } = createField('', true)
    pressDown(field.agentPress)
    manual.fire()
    isRecording.value = false
    lift()
    expect(ports.record.mock.calls).toEqual([['start']])
  })
})

describe('the microphone next to Send', () => {
  it('starts a dictation on a tap', () => {
    const { ports, field } = createField('peas', true)
    tap(field.microphonePress)
    expect(ports.record.mock.calls).toEqual([['start']])
    expect(ports.send).not.toHaveBeenCalled()
  })

  it('dictates while a finger holds it', () => {
    const { ports, field, manual } = createField('peas', true)
    pressDown(field.microphonePress)
    manual.fire()
    expect(ports.record.mock.calls).toEqual([['start']])
    lift()
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.send).not.toHaveBeenCalled()
  })

  it('starts nothing when the field closed before the delay ended', () => {
    const { ports, field, manual } = createField('peas', true)
    pressDown(field.microphonePress)
    field.close()
    manual.fire()
    expect(ports.record).not.toHaveBeenCalled()
  })
})

it('closes the field and keeps its text', () => {
  const { ports, field } = createField('peas', true)
  field.close()
  expect(ports.isOpen.value).toBe(false)
  expect(ports.text.value).toBe('peas')
})

it('clears the text and leaves the field open', () => {
  const { ports, field } = createField('peas', true)
  field.clear()
  expect(ports.text.value).toBe('')
  expect(ports.isOpen.value).toBe(true)
})

describe('a tap the lock keeps from its action', () => {
  it('reports the sending and keeps the text and the field', () => {
    const { ports, field } = createField('peas in March', true, false, 'send')
    tap(field.agentPress)
    expect(ports.reportLocked).toHaveBeenCalledExactlyOnceWith('send')
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.text.value).toBe('peas in March')
    expect(ports.isOpen.value).toBe(true)
  })

  it('opens the field and reports the start of a dictation while the sending is locked', () => {
    const { ports, field } = createField('', false, false, 'send')
    tap(field.agentPress)
    expect(ports.isOpen.value).toBe(true)
    expect(ports.reportLocked).not.toHaveBeenCalled()
    tap(field.agentPress)
    expect(ports.reportLocked).toHaveBeenCalledExactlyOnceWith('start')
    expect(ports.record).not.toHaveBeenCalled()
  })

  it.each([
    ['agentPress', '', false],
    ['microphonePress', 'peas', true],
  ] as const)('reports a finger that holds %s once and ends the hold', (name, text, isOpen) => {
    const { ports, field, manual } = createField(text, isOpen, false, 'send')
    pressDown(field[name])
    manual.fire()
    lift()
    tap(field[name])
    expect(ports.reportLocked).toHaveBeenCalledExactlyOnceWith('start')
    expect(ports.record).not.toHaveBeenCalled()
    expect(ports.isOpen.value).toBe(isOpen)
  })

  it('reports a tap on the microphone next to Send while the sending is locked', () => {
    const { ports, field } = createField('peas', true, false, 'send')
    tap(field.microphonePress)
    expect(ports.reportLocked).toHaveBeenCalledExactlyOnceWith('start')
    expect(ports.record).not.toHaveBeenCalled()
  })

  it.each([
    ['open', false],
    ['start', true],
  ] as const)('reports %s while every tap is locked', (name, isOpen) => {
    const { ports, field } = createField('', isOpen, false, 'all')
    tap(field.agentPress)
    expect(ports.reportLocked).toHaveBeenCalledExactlyOnceWith(name)
    expect(ports.isOpen.value).toBe(isOpen)
    expect(ports.record).not.toHaveBeenCalled()
  })

  it('stops a running dictation and dictates on a long press while every tap is locked', () => {
    const { ports, field, manual } = createField('', false, false, 'all')
    pressDown(field.agentPress)
    manual.fire()
    expect(ports.record).toHaveBeenLastCalledWith('start')
    lift()
    expect(ports.record).toHaveBeenLastCalledWith('stop')
    expect(ports.reportLocked).not.toHaveBeenCalled()
  })
})
