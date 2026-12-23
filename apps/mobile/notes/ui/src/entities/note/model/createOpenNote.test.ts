import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createNoteApi } from '../api/notes'
import type { NoteApi } from '../lib/note'
import { createOpenNote } from './createOpenNote'

const STAMP = { path: 'Kept.md', size: 10n, mtime: 1n, hash: 'f1' }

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

function createVault(bodies: Record<string, string>) {
  const isFailing = { value: false }
  const isHeld = { value: false }
  const held: Array<() => void> = []
  const transport = createCoreTransport({
    notes: {
      readNote: (request) => {
        if (isFailing.value) return { error: NOTE_ERROR_CODE.NOT_FOUND }
        const answer = { body: bodies[request.path] ?? '' }
        if (!isHeld.value) return answer
        return new Promise((resolve) => held.push(() => resolve(answer)))
      },
      writeNote: (request) => {
        bodies[request.path] = request.body
        return {}
      },
    },
  })
  return {
    notes: createNoteApi(createMobileClients(transport).notes),
    bodies,
    isFailing,
    isHeld,
    held,
  }
}

describe('createOpenNote refresh', () => {
  it('reads the note again after it changed underneath', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const note = createOpenNote(vault.notes, 'Cooking.md')
    await note.read()

    vault.bodies['Cooking.md'] = 'salt and pepper'
    await note.refresh()

    expect(note.prose.value).toBe('salt and pepper')
  })

  it('keeps the edits not yet saved when the note changed underneath', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const note = createOpenNote(vault.notes, 'Cooking.md')
    await note.read()
    note.prose.value = 'salt and cumin'

    vault.bodies['Cooking.md'] = 'salt and pepper'
    await note.refresh()

    expect(note.prose.value).toBe('salt and cumin')
  })

  it('keeps the shown text when the note cannot be read again', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const note = createOpenNote(vault.notes, 'Cooking.md')
    await note.read()

    vault.isFailing.value = true
    await note.refresh()

    expect(note.prose.value).toBe('salt')
  })

  it('reads the note again for a change that came while it was being read', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const note = createOpenNote(vault.notes, 'Cooking.md')
    vault.isHeld.value = true
    const reading = note.read()
    await vi.waitFor(() => expect(vault.held).toHaveLength(1))

    vault.isHeld.value = false
    vault.bodies['Cooking.md'] = 'salt and pepper'
    await note.refresh()
    vault.held[0]?.()
    await reading

    expect(note.prose.value).toBe('salt and pepper')
  })

  it('reads nothing before the first read', async () => {
    const vault = createVault({ 'Cooking.md': 'salt' })
    const note = createOpenNote(vault.notes, 'Cooking.md')

    await note.refresh()

    expect(note.prose.value).toBe('')
  })
})

describe('createOpenNote keepEdits', () => {
  it('writes the edits once, and nothing when there are none', async () => {
    const { notes, bodies } = createVault({ 'Kept.md': 'One line.' })
    const written: string[] = []
    const note = createOpenNote(
      {
        ...notes,
        writeNote: (path, prose, baseline) => {
          written.push(prose)
          return notes.writeNote(path, prose, baseline)
        },
      },
      'Kept.md',
    )
    await note.read()
    await note.keepEdits()
    expect(written).toStrictEqual([])

    note.prose.value = 'Two lines.'
    await Promise.all([note.keep(), note.keepEdits()])

    expect(written).toStrictEqual(['Two lines.'])
    expect(bodies['Kept.md']).toBe('Two lines.')
  })

  it('shows a change made after the edits were written', async () => {
    const { notes, bodies } = createVault({ 'Kept.md': 'One line.' })
    const note = createOpenNote(notes, 'Kept.md')
    await note.read()
    note.prose.value = 'Two lines.'
    await note.keepEdits()

    bodies['Kept.md'] = 'Two lines.\nThree.'
    await note.refresh()

    expect(note.prose.value).toBe('Two lines.\nThree.')
  })

  it('writes at the new path after a rename', async () => {
    const { notes, bodies } = createVault({ 'Kept.md': 'One line.' })
    const path = ref('Kept.md')
    const note = createOpenNote(notes, path)
    await note.read()
    note.prose.value = 'Two lines.'

    path.value = 'Moved.md'
    await note.keepEdits()

    expect(bodies).toStrictEqual({ 'Kept.md': 'One line.', 'Moved.md': 'Two lines.' })
  })
})

describe('createOpenNote typing during a save', () => {
  it('writes the text typed while the save before it was running', async () => {
    let body = 'One line.\n'
    let hash = 'f1'
    const holds: Array<() => void> = []
    const getStat = () => ({ path: 'Kept.md', size: BigInt(body.length), mtime: 1n, hash })
    const transport = createCoreTransport({
      notes: {
        readNote: () => ({ body, fileStat: getStat() }),
        writeNote: async (request) => {
          await new Promise<void>((resolve) => holds.push(resolve))
          const { prose, fileStat } = request.baseline ?? {}
          if (prose !== body && fileStat?.hash !== hash) return { error: NOTE_ERROR_CODE.CHANGED }
          body = request.body.endsWith('\n') ? request.body : `${request.body}\n`
          hash += '+'
          return { fileStat: getStat() }
        },
      },
    })
    const note = createOpenNote(createNoteApi(createMobileClients(transport).notes), 'Kept.md')
    await note.read()

    note.prose.value = 'Two'
    const first = note.keepEdits()
    await vi.waitFor(() => expect(holds).toHaveLength(1))
    note.prose.value = 'Two lines.'
    holds[0]?.()
    await first
    const second = note.keepEdits()
    await vi.waitFor(() => expect(holds).toHaveLength(2))
    holds[1]?.()

    expect(await second).toStrictEqual({ ok: true, value: null })
    expect(body).toBe('Two lines.\n')
  })
})
