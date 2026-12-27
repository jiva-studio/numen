import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import type { NoteApi } from '@/entities/note'
import { createNoteEditor } from './createNoteEditor'

describe('createNoteEditor', () => {
  it('writes nothing when save is called while the note is still reading', async () => {
    let finishRead: (answer: Awaited<ReturnType<NoteApi['readNote']>>) => void = () => undefined
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const notes: Pick<NoteApi, 'readNote' | 'writeNote'> = {
      readNote: vi.fn(
        () =>
          new Promise<Awaited<ReturnType<NoteApi['readNote']>>>((resolve) => {
            finishRead = resolve
          }),
      ),
      writeNote,
    }
    const onFailure = vi.fn()
    const onClose = vi.fn()

    const editor = createNoteEditor({
      notes,
      path: 'Important.md',
      timer: browserTimer,
      onFailure,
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
    const stamp = { path: 'Important.md', size: 8n, mtime: 1n, hash: 'f1' }
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const notes: Pick<NoteApi, 'readNote' | 'writeNote'> = {
      readNote: vi.fn().mockResolvedValue({ ok: true, value: { prose: 'Existing', stamp } }),
      writeNote,
    }
    const onFailure = vi.fn()
    const onClose = vi.fn()

    const editor = createNoteEditor({
      notes,
      path: 'Important.md',
      timer: browserTimer,
      onFailure,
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
    expect(onFailure).not.toHaveBeenCalled()
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})
