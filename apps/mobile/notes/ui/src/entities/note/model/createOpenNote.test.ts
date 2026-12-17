import { describe, expect, it, vi } from 'vitest'
import type { NoteApi } from '../lib/note'
import { createOpenNote } from './createOpenNote'

const STAMP = { path: 'Kept.md', size: 10n, mtime: 1n }

describe('createOpenNote', () => {
  it('counts as being read before its first read starts', () => {
    const notes: Pick<NoteApi, 'readNote' | 'writeNote'> = { readNote: vi.fn(), writeNote: vi.fn() }

    expect(createOpenNote(notes, 'Kept.md').isReading.value).toBe(true)
  })

  it('refuses to write while the note is still being read', async () => {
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

    const note = createOpenNote(notes, 'Kept.md')
    const readPromise = note.read()

    const keepAnswer = await note.keep()

    expect(keepAnswer.ok).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()

    finishRead({ ok: true, value: { prose: 'Existing', stamp: STAMP } })
    await readPromise

    expect(note.prose.value).toBe('Existing')
    expect(note.isReading.value).toBe(false)
  })

  it('refuses to write after reading fails', async () => {
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const notes: Pick<NoteApi, 'readNote' | 'writeNote'> = {
      readNote: vi.fn().mockResolvedValue({ ok: false, error: 'not found' }),
      writeNote,
    }

    const note = createOpenNote(notes, 'Gone.md')
    const readAnswer = await note.read()

    expect(readAnswer).toStrictEqual({ ok: false, error: 'not found' })
    expect(note.isReading.value).toBe(false)

    const keepAnswer = await note.keep()

    expect(keepAnswer.ok).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()
  })

  it('refuses to write while a subsequent read is in flight', async () => {
    let finishSecondRead: (answer: Awaited<ReturnType<NoteApi['readNote']>>) => void = () =>
      undefined
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const readNote = vi
      .fn()
      .mockResolvedValueOnce({ ok: true, value: { prose: 'First', stamp: STAMP } })
      .mockImplementationOnce(
        () =>
          new Promise<Awaited<ReturnType<NoteApi['readNote']>>>((resolve) => {
            finishSecondRead = resolve
          }),
      )
    const notes: Pick<NoteApi, 'readNote' | 'writeNote'> = { readNote, writeNote }

    const note = createOpenNote(notes, 'Kept.md')
    await note.read()

    const secondRead = note.read()
    const keepAnswer = await note.keep()

    expect(keepAnswer.ok).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()

    finishSecondRead({ ok: true, value: { prose: 'Second', stamp: STAMP } })
    await secondRead
  })

  it('writes the edited prose against the baseline from read once reading succeeds', async () => {
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const notes: Pick<NoteApi, 'readNote' | 'writeNote'> = {
      readNote: vi
        .fn()
        .mockResolvedValue({ ok: true, value: { prose: 'One line.\n', stamp: STAMP } }),
      writeNote,
    }

    const note = createOpenNote(notes, 'Kept.md')
    await note.read()

    note.prose.value = 'Two lines.\n'
    const keepAnswer = await note.keep()

    expect(keepAnswer).toStrictEqual({ ok: true, value: null })
    expect(writeNote).toHaveBeenCalledWith('Kept.md', 'Two lines.\n', {
      prose: 'One line.\n',
      stamp: STAMP,
    })
  })
})
