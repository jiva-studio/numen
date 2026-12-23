/**
 * An open note with edits that another writer changes, over the real note client and a core in memory.
 */
import { describe, expect, it, vi } from 'vitest'
import { createNoteCore } from '@/shared/testing/noteCore'
import { createNoteApi } from '../api/notes'
import { createOpenNote } from './createOpenNote'

const LIST = 'Shopping list.md'
const SAVED = { ok: true, value: null }

async function openList(text: string) {
  const core = createNoteCore({ [LIST]: text })
  const note = createOpenNote(createNoteApi(core.clients.notes), LIST)
  await note.read()
  return { core, note }
}

describe('an open note with edits that changed elsewhere', () => {
  it('takes a change of another line into the text and saves both', async () => {
    const { core, note } = await openList('milk\nbread\n')
    note.prose.value = 'milk, eggs\nbread\n'

    core.changeNote(LIST, 'milk\nbread\ntea\n')
    await note.refresh()

    expect(note.prose.value).toBe('milk, eggs\nbread\ntea\n')
    expect(await note.keep()).toStrictEqual(SAVED)
    expect(core.getText(LIST)).toBe('milk, eggs\nbread\ntea\n')
  })

  it('keeps both texts of a line both changed, once each after every later change', async () => {
    const { core, note } = await openList('milk\nbread\n')
    note.prose.value = 'milk, eggs\nbread\n'

    core.changeNote(LIST, 'oat milk\nbread\n')
    await note.refresh()
    expect(note.prose.value).toBe('milk, eggs\noat milk\nbread\n')

    core.changeNote(LIST, 'oat milk\nbread\ntea\n')
    await note.refresh()
    expect(await note.keep()).toStrictEqual(SAVED)
    expect(core.getText(LIST)).toBe('milk, eggs\noat milk\nbread\ntea\n')
  })

  it.each(['keep', 'keepEdits'] as const)(
    'saves both with %s when the change was not told yet',
    async (save) => {
      const { core, note } = await openList('milk\nbread\n')
      note.prose.value = 'milk, eggs\nbread\n'
      core.changeNote(LIST, 'milk\nbread\ntea\n', false)

      expect(await note[save]()).toStrictEqual(SAVED)

      expect(core.getText(LIST)).toBe('milk, eggs\nbread\ntea\n')
      await vi.waitFor(() => expect(note.prose.value).toBe('milk, eggs\nbread\ntea\n'))
    },
  )

  it('saves both when the note changes during a write of the edits', async () => {
    const { core, note } = await openList('milk\nbread\n')
    note.prose.value = 'milk, eggs\nbread\n'
    core.writeGate.close()
    const saving = note.keepEdits()
    await vi.waitFor(() => expect(core.writeGate.getWaitingCount()).toBe(1))

    core.changeNote(LIST, 'milk\nbread\ntea\n')
    const refreshing = note.refresh()
    core.writeGate.open()
    await refreshing

    expect(await saving).toStrictEqual(SAVED)
    expect(await note.keepEdits()).toStrictEqual(SAVED)
    expect(core.getText(LIST)).toBe('milk, eggs\nbread\ntea\n')
  })

  it('keeps what is typed while the change is being read', async () => {
    const { core, note } = await openList('milk\nbread\n')
    core.changeNote(LIST, 'milk\nbread\ntea\n')
    core.readGate.close()
    const refreshing = note.refresh()
    await vi.waitFor(() => expect(core.readGate.getWaitingCount()).toBe(1))
    note.prose.value = 'milk, eggs\nbread\n'
    core.readGate.open()
    await refreshing

    expect(note.prose.value).toBe('milk, eggs\nbread\ntea\n')
  })

  it.each(['keep', 'keepEdits'] as const)(
    'makes a removed note again with %s, with the text of the person',
    async (save) => {
      const { core, note } = await openList('milk\n')
      note.prose.value = 'milk, eggs\n'
      core.removeNote(LIST)
      await note.refresh()
      expect(note.prose.value).toBe('milk, eggs\n')

      expect(await note[save]()).toStrictEqual(SAVED)

      expect(core.getText(LIST)).toBe('milk, eggs\n')
    },
  )

  it('keeps the text and the change from elsewhere when the core refuses the text', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = '---\nmilk, eggs\n'
    core.changeNote(LIST, 'milk\nbread\n', false)

    expect((await note.keepEdits()).ok).toBe(false)

    expect(note.prose.value).toContain('milk, eggs')
    expect(core.getText(LIST)).toBe('milk\nbread\n')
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
