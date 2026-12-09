import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type { Core } from '../lib/core'
import { createNoteEditor } from './createNoteEditor'

describe('a note editor', () => {
  it('writes nothing when Keep is pressed while the note is reading', async () => {
    let finishRead: (answer: Awaited<ReturnType<Core['readNote']>>) => void = () => undefined
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const core = {
      readNote: vi.fn(
        () =>
          new Promise<Awaited<ReturnType<Core['readNote']>>>((resolve) => {
            finishRead = resolve
          }),
      ),
      writeNote,
    } as unknown as Core
    const onError = vi.fn()
    const onClose = vi.fn()

    const editor = createNoteEditor({
      core,
      path: 'Important.md',
      onError,
      onClose,
    })
    editor.open()
    editor.save()
    await flushPromises()

    expect(writeNote).not.toHaveBeenCalled()
    expect(onClose).not.toHaveBeenCalled()

    finishRead({ ok: true, value: { prose: 'Existing', stamp: null } })
    await flushPromises()

    expect(editor.prose.value).toBe('Existing')
    expect(writeNote).not.toHaveBeenCalled()
  })

  it('writes the edited text against the read baseline once reading finishes', async () => {
    const stamp = { path: 'Important.md', size: 8n, mtime: 1n }
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const core = {
      readNote: vi.fn().mockResolvedValue({ ok: true, value: { prose: 'Existing', stamp } }),
      writeNote,
    } as unknown as Core
    const onError = vi.fn()
    const onClose = vi.fn()

    const editor = createNoteEditor({
      core,
      path: 'Important.md',
      onError,
      onClose,
    })
    editor.open()
    await flushPromises()

    editor.setProse('Updated')
    editor.save()
    await flushPromises()

    expect(writeNote).toHaveBeenCalledWith('Important.md', 'Updated', {
      prose: 'Existing',
      stamp,
    })
    expect(onError).not.toHaveBeenCalled()
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})
