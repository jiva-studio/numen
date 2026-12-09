import { describe, expect, it, vi } from 'vitest'
import type { Core } from '../lib/core'
import { createNote } from './createNote'

const STAMP = { path: 'Kept.md', size: 10n, mtime: 1n }

describe('keeping a note', () => {
  it('refuses to write while the note is still being read', async () => {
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

    const note = createNote(core, 'Kept.md')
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
    const core = {
      readNote: vi.fn().mockResolvedValue({ ok: false, error: 'not found' }),
      writeNote,
    } as unknown as Core

    const note = createNote(core, 'Gone.md')
    const readAnswer = await note.read()

    expect(readAnswer).toStrictEqual({ ok: false, error: 'not found' })
    expect(note.isReading.value).toBe(false)

    const keepAnswer = await note.keep()

    expect(keepAnswer.ok).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()
  })

  it('refuses to write while a subsequent read is in flight', async () => {
    let finishSecondRead: (answer: Awaited<ReturnType<Core['readNote']>>) => void = () => undefined
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const readNote = vi
      .fn()
      .mockResolvedValueOnce({ ok: true, value: { prose: 'First', stamp: STAMP } })
      .mockImplementationOnce(
        () =>
          new Promise<Awaited<ReturnType<Core['readNote']>>>((resolve) => {
            finishSecondRead = resolve
          }),
      )
    const core = { readNote, writeNote } as unknown as Core

    const note = createNote(core, 'Kept.md')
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
    const core = {
      readNote: vi
        .fn()
        .mockResolvedValue({ ok: true, value: { prose: 'One line.\n', stamp: STAMP } }),
      writeNote,
    } as unknown as Core

    const note = createNote(core, 'Kept.md')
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
