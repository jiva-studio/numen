import { effectScope, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { createManualTimer } from '@/shared/fixtures/timer'
import { useMessageField } from './useMessageField'

const down = () => new PointerEvent('pointerdown', { clientX: 300, button: 0 })

const createField = (text = '', isOpen = false, isPinned = false) => {
  const manual = createManualTimer()
  const ports = {
    text: ref(text),
    isOpen: ref(isOpen),
    isPinned: () => isPinned,
    timer: manual.timer,
    send: vi.fn(),
    record: vi.fn(),
  }
  const field = effectScope().run(() => useMessageField(ports))!
  const tap = () => {
    field.press.onPointerDown(down())
    field.press.onPointerUp()
    field.press.onClick()
  }
  const hold = () => {
    field.press.onPointerDown(down())
    manual.fire()
  }
  return { ports, field, tap, hold }
}

describe('a tap on the agent button', () => {
  it('opens a closed field', () => {
    const { ports, tap } = createField()
    tap()
    expect(ports.isOpen.value).toBe(true)
    expect(ports.send).not.toHaveBeenCalled()
  })

  it('sends the trimmed words of an open field, empties it and closes it', () => {
    const { ports, tap } = createField('  peas in March ', true)
    tap()
    expect(ports.send).toHaveBeenCalledWith('peas in March')
    expect(ports.text.value).toBe('')
    expect(ports.isOpen.value).toBe(false)
  })

  it('keeps a pinned field open after sending', () => {
    const { ports, field, tap } = createField('peas', false, true)
    tap()
    expect(ports.send).toHaveBeenCalledWith('peas')
    expect(field.state.value.isOpen).toBe(true)
    expect(ports.text.value).toBe('')
  })

  it('leaves an open pinned field open after sending', () => {
    const { ports, tap } = createField('peas', true, true)
    tap()
    expect(ports.send).toHaveBeenCalledWith('peas')
    expect(ports.isOpen.value).toBe(true)
  })

  it('sends nothing from an empty open field', () => {
    const { ports, tap } = createField('   ', true)
    tap()
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.isOpen.value).toBe(true)
  })
})

describe('a hold on the agent button', () => {
  it('opens the field and starts recording on a hold', () => {
    const { ports, field, hold } = createField()
    hold()
    expect(ports.isOpen.value).toBe(true)
    expect(ports.record).toHaveBeenCalledWith('start')
    expect(field.state.value.isRecording).toBe(true)
    expect(field.tone.value).toBe('alarm')
    expect(field.icon.value).toBe('microphone')
  })

  it('keeps what was heard when the finger is lifted', () => {
    const { ports, field, hold } = createField()
    hold()
    ports.text.value = 'buy seeds'
    field.press.onPointerUp()
    expect(ports.record).toHaveBeenLastCalledWith('stop')
    expect(ports.text.value).toBe('buy seeds')
    expect(ports.isOpen.value).toBe(true)
  })

  it('puts the text back as it was when the browser takes the pointer away', () => {
    const { ports, field, hold } = createField('water', true)
    hold()
    ports.text.value = 'water the beds'
    field.press.onPointerCancel()
    expect(ports.record).toHaveBeenLastCalledWith('cancel')
    expect(ports.text.value).toBe('water')
    expect(ports.isOpen.value).toBe(true)
  })

  it('closes the field it opened when it heard nothing', () => {
    const { ports, field, hold } = createField()
    hold()
    field.press.onPointerUp()
    expect(ports.isOpen.value).toBe(false)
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
