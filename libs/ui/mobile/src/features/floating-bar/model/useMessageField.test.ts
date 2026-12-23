import { effectScope, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { useMessageField } from './useMessageField'

const createField = (text = '', isOpen = false, isPinned = false) => {
  const isRecording = ref(false)
  const ports = {
    text: ref(text),
    isOpen: ref(isOpen),
    isPinned: () => isPinned,
    isRecording: () => isRecording.value,
    send: vi.fn(),
    record: vi.fn(),
  }
  const field = effectScope().run(() => useMessageField(ports))!
  return { ports, field, isRecording }
}

describe('a tap on the agent button', () => {
  it('opens a closed field and starts no dictation', () => {
    const { ports, field } = createField()
    field.onTap()
    expect(ports.isOpen.value).toBe(true)
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.record).not.toHaveBeenCalled()
  })

  it('sends the trimmed words of an open field, empties it and closes it', () => {
    const { ports, field } = createField('  peas in March ', true)
    field.onTap()
    expect(ports.send).toHaveBeenCalledExactlyOnceWith('peas in March')
    expect(ports.record).not.toHaveBeenCalled()
    expect(ports.text.value).toBe('')
    expect(ports.isOpen.value).toBe(false)
  })

  it('keeps a pinned field open after sending', () => {
    const { ports, field } = createField('peas', false, true)
    field.onTap()
    expect(ports.send).toHaveBeenCalledWith('peas')
    expect(field.state.value.isOpen).toBe(true)
    expect(ports.text.value).toBe('')
  })

  it('leaves an open pinned field open after sending', () => {
    const { ports, field } = createField('peas', true, true)
    field.onTap()
    expect(ports.send).toHaveBeenCalledWith('peas')
    expect(ports.isOpen.value).toBe(true)
  })

  it('starts a dictation in an open field that holds only blanks', () => {
    const { ports, field } = createField('   ', true)
    field.onTap()
    expect(ports.record).toHaveBeenCalledExactlyOnceWith('start')
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.isOpen.value).toBe(true)
  })

  it('ends a running dictation, keeps the words heard and sends them only with the next tap', () => {
    const { ports, field, isRecording } = createField('', true)
    field.onTap()
    isRecording.value = true
    ports.text.value = 'buy seeds'
    field.onTap()
    expect(ports.record.mock.calls).toEqual([['start'], ['stop']])
    expect(ports.send).not.toHaveBeenCalled()
    expect(ports.text.value).toBe('buy seeds')
    expect(ports.isOpen.value).toBe(true)

    isRecording.value = false
    field.onTap()
    expect(ports.send).toHaveBeenCalledExactlyOnceWith('buy seeds')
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
