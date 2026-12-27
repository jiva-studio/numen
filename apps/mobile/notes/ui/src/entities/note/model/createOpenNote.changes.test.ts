/**
 * An open note with edits that another writer changes, over the real note client and a core in memory.
 */
import { describe, expect, it, vi } from 'vitest'
import { ref, type MaybeRef } from 'vue'
import { asFailure } from '@numen/result'
import { createNoteCore } from '@/shared/testing/noteCore'
import { createNoteApi } from '../api/notes'
import { createOpenNote } from './createOpenNote'

const LIST = 'Shopping list.md'
const SAVED = { ok: true, value: null }

async function openList(text: string, path: MaybeRef<string> = LIST) {
  const core = createNoteCore({ [LIST]: text })
  const note = createOpenNote(createNoteApi(core.clients.notes), path)
  await note.read()
  return { core, note }
}

describe('an open note with edits that changed elsewhere', () => {
  it('is written with the text of the person, and the other version goes to a conflict copy', async () => {
    const { core, note } = await openList('milk\nbread\n')
    note.prose.value = 'milk, eggs\nbread\n'

    core.changeNote(LIST, 'milk\nbread\ntea\n')
    await note.refresh()

    expect(note.prose.value).toBe('milk, eggs\nbread\n')
    expect(core.getText(LIST)).toBe('milk, eggs\nbread\n')
    expect(core.getCopies(LIST)).toEqual(['milk\nbread\ntea\n'])
  })

  it('has one conflict copy for each later change', async () => {
    const { core, note } = await openList('milk\n')
    for (const [typed, elsewhere] of [
      ['milk, eggs', 'oat milk\n'],
      ['milk, eggs, tea', 'soy milk\n'],
    ] as const) {
      note.prose.value = typed
      core.changeNote(LIST, elsewhere)
      await note.refresh()
      await note.refresh()
    }

    expect(core.getText(LIST)).toBe('milk, eggs, tea\n')
    expect(core.getCopies(LIST)).toEqual(['oat milk\n', 'soy milk\n'])
  })

  it.each(['keep', 'keepEdits'] as const)(
    'keeps both versions with %s when the change was not told yet',
    async (save) => {
      const { core, note } = await openList('milk\n')
      note.prose.value = 'milk, eggs\n'
      core.changeNote(LIST, 'oat milk\n', false)

      expect(await note[save]()).toStrictEqual(SAVED)

      expect(note.prose.value).toBe('milk, eggs\n')
      expect(core.getText(LIST)).toBe('milk, eggs\n')
      expect(core.getCopies(LIST)).toEqual(['oat milk\n'])
    },
  )

  it('keeps both versions when the note changes during a write of the edits', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs\n'
    core.writeGate.close()
    const saving = note.keepEdits()
    await vi.waitFor(() => expect(core.writeGate.getWaitingCount()).toBe(1))

    core.changeNote(LIST, 'oat milk\n')
    const refreshing = note.refresh()
    core.writeGate.open()
    await refreshing

    expect(await saving).toStrictEqual(SAVED)
    expect(core.getText(LIST)).toBe('milk, eggs\n')
    expect(core.getCopies(LIST)).toEqual(['oat milk\n'])
  })

  it('keeps both versions of a note typed in while the change is being read', async () => {
    const { core, note } = await openList('milk\n')
    core.changeNote(LIST, 'oat milk\n')
    core.readGate.close()
    const refreshing = note.refresh()
    await vi.waitFor(() => expect(core.readGate.getWaitingCount()).toBe(1))
    note.prose.value = 'milk, eggs\n'
    core.readGate.open()
    await refreshing

    expect(note.prose.value).toBe('milk, eggs\n')
    expect(core.getText(LIST)).toBe('milk, eggs\n')
    expect(core.getCopies(LIST)).toEqual(['oat milk\n'])
  })

  it('is not written again when the change is its own last save', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    await note.keep()
    note.prose.value = 'milk, eggs, tea'

    await note.refresh()

    expect(note.prose.value).toBe('milk, eggs, tea')
    expect(core.written).toEqual([LIST])
  })

  it('shows the text of the person after its save, without the line break the core adds', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    await note.keepExisting()

    await note.refresh()
    expect(note.prose.value).toBe('milk, eggs')
    expect(note.hasEdits()).toBe(false)
    note.prose.value = 'milk, eggs, tea'
    await note.keepExisting()

    expect(core.getText(LIST)).toBe('milk, eggs, tea\n')
    expect(core.getCopies(LIST)).toEqual([])
  })

  it.each(['keep', 'keepEdits'] as const)(
    'is made again with %s when it was removed, with the text of the person',
    async (save) => {
      const { core, note } = await openList('milk\n')
      note.prose.value = 'milk, eggs\n'
      core.removeNote(LIST)
      await note.refresh()
      expect(note.prose.value).toBe('milk, eggs\n')
      expect(core.listPaths()).toEqual([])

      expect(await note[save]()).toStrictEqual(SAVED)

      expect(core.getText(LIST)).toBe('milk, eggs\n')
    },
  )

  it('is written at its new path when the rename arrives during the save', async () => {
    const path = ref(LIST)
    const { core, note } = await openList('milk\n', path)
    note.prose.value = 'milk, eggs\n'
    core.writeGate.close()
    const saving = note.keep()
    await vi.waitFor(() => expect(core.writeGate.getWaitingCount()).toBe(1))
    core.removeNote(LIST)
    core.changeNote('Food.md', 'milk\n')
    path.value = 'Food.md'
    core.writeGate.open()

    expect(await saving).toStrictEqual(SAVED)

    expect(core.listPaths()).toEqual(['Food.md'])
    expect(core.getText('Food.md')).toBe('milk, eggs\n')
  })

  it('stays with the text of the person and the change from elsewhere when the core rejects the text', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = '---\nmilk, eggs\n'
    core.changeNote(LIST, 'milk\nbread\n')
    await note.refresh()

    expect((await note.keepEdits()).ok).toBe(false)

    expect(note.prose.value).toBe('---\nmilk, eggs\n')
    expect(core.getText(LIST)).toBe('milk\nbread\n')
    expect(core.getCopies(LIST)).toEqual([])
  })
})

describe('an open note whose save got no answer', () => {
  it('has no conflict copy of the text of the person after the next save', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    core.loseNextAnswer()
    await expect(note.keepEdits()).rejects.toThrow()

    note.prose.value = 'milk, eggs, tea'
    expect(await note.keepEdits()).toStrictEqual(SAVED)

    expect(core.getText(LIST)).toBe('milk, eggs, tea\n')
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('is written again when the person went back to the text before it', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    core.loseNextAnswer()
    await expect(note.keepEdits()).rejects.toThrow()

    note.prose.value = 'milk\n'
    await note.refresh()

    expect(note.prose.value).toBe('milk\n')
    expect(core.getText(LIST)).toBe('milk\n')
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('is not written while the note cannot be read, since the text of the person can be in it', async () => {
    const core = createNoteCore({ [LIST]: 'milk\n' })
    const api = createNoteApi(core.clients.notes)
    const failure = { value: false }
    const note = createOpenNote(
      {
        ...api,
        readNote: (path) =>
          failure.value ? Promise.resolve(asFailure('It is not readable')) : api.readNote(path),
      },
      LIST,
    )
    await note.read()
    note.prose.value = 'milk, eggs'
    core.loseNextAnswer()
    await expect(note.keepExisting()).rejects.toThrow()

    note.prose.value = 'milk, eggs, tea'
    failure.value = true
    expect((await note.keepExisting()).ok).toBe(false)
    failure.value = false
    expect(await note.keepExisting()).toStrictEqual(SAVED)

    expect(core.getText(LIST)).toBe('milk, eggs, tea\n')
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('has a conflict copy of a change that came after it', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    core.loseNextAnswer()
    await expect(note.keepEdits()).rejects.toThrow()
    core.changeNote(LIST, 'oat milk\n', false)

    expect(await note.keepEdits()).toStrictEqual(SAVED)

    expect(core.getText(LIST)).toBe('milk, eggs\n')
    expect(core.getCopies(LIST)).toEqual(['oat milk\n'])
  })
})

describe('an open note whose save must find the note', () => {
  it('is an error when the note was removed, and the note is not made again', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs\n'
    core.removeNote(LIST, false)

    expect((await note.keepExisting()).ok).toBe(false)

    expect(core.listPaths()).toEqual([])
    expect(note.prose.value).toBe('milk, eggs\n')
  })

  it('has one conflict copy when the note changed', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs\n'
    core.changeNote(LIST, 'oat milk\n', false)

    expect(await note.keepExisting()).toStrictEqual(SAVED)
    await note.keepExisting()

    expect(core.getText(LIST)).toBe('milk, eggs\n')
    expect(core.getCopies(LIST)).toEqual(['oat milk\n'])
  })
})

describe('an open note with no edits', () => {
  it('is kept at once while it is read again', async () => {
    const { core, note } = await openList('milk\n')
    core.readGate.close()
    const refreshing = note.refresh()

    expect(await note.keepEdits()).toStrictEqual(SAVED)

    core.readGate.open()
    await refreshing
  })

  it('is not written when the person is done', async () => {
    const { core, note } = await openList('milk\n')

    expect(await note.keep()).toStrictEqual(SAVED)

    expect(core.written).toStrictEqual([])
  })

  it('is not made again when it was removed', async () => {
    const { core, note } = await openList('milk\n')
    core.removeNote(LIST)
    await note.refresh()

    expect(await note.keep()).toStrictEqual(SAVED)

    expect(core.listPaths()).toStrictEqual([])
  })
})
