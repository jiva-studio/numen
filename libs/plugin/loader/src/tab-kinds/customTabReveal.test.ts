import { describe, expect, it, vi } from 'vitest'
import type { EditorHandle } from '@numen/plugin-sdk'
import { createLineReveal } from './customTabReveal'

const createEditor = () => {
  const settle: (() => void)[] = []
  const reveal = vi.fn(
    (_line: number) => new Promise<void>((resolve) => settle.push(resolve)),
  )
  const handle: EditorHandle = { reveal }
  return { handle, reveal, settle: () => settle.splice(0).forEach((resolve) => resolve()) }
}

describe('the requested line of a note tab', () => {
  it('is revealed once the editor is attached', async () => {
    const lines = createLineReveal()
    const editor = createEditor()

    const requested = lines.reveal(7)
    expect(editor.reveal).not.toHaveBeenCalled()
    const attached = lines.attach(editor.handle)
    editor.settle()
    await Promise.all([requested, attached])

    expect(editor.reveal).toHaveBeenCalledWith(7)
  })

  it('is revealed at once where the editor is already attached', async () => {
    const lines = createLineReveal()
    const editor = createEditor()
    const attached = lines.attach(editor.handle)

    const requested = lines.reveal(3)
    editor.settle()
    await Promise.all([attached, requested])

    expect(editor.reveal).toHaveBeenCalledExactlyOnceWith(3)
  })

  it('is handed over before the editor holds any text, and not offered again once it settles', async () => {
    const lines = createLineReveal()
    const editor = createEditor()
    lines.attach(editor.handle).catch(() => undefined)

    const requested = lines.reveal(2)
    expect(editor.reveal).toHaveBeenCalledExactlyOnceWith(2)
    editor.settle()
    await requested

    await lines.attach(editor.handle)

    expect(editor.reveal).toHaveBeenCalledOnce()
  })

  it('is offered to the next editor where the first one is taken away before it settles', async () => {
    const lines = createLineReveal()
    const first = createEditor()
    const second = createEditor()
    lines.attach(first.handle).catch(() => undefined)
    lines.reveal(5).catch(() => undefined)

    lines.attach(null).catch(() => undefined)
    const attached = lines.attach(second.handle)
    first.settle()
    second.settle()
    await attached

    expect(second.reveal).toHaveBeenCalledExactlyOnceWith(5)
  })

  it('passes on the failure of the editor', async () => {
    const lines = createLineReveal()
    const failure = new Error('no view')
    lines.attach({ reveal: () => Promise.reject(failure) }).catch(() => undefined)

    await expect(lines.reveal(1)).rejects.toBe(failure)
  })
})
