/**
 * An open note with edits that another writer changes: what the page writes and over which version, over the real note
 * client. The core keeps every version a write is not over in a conflict copy.
 */
import { describe, expect, it, vi } from 'vitest'
import { ref, type MaybeRef } from 'vue'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createLostConnection } from '@numen/core-client/testing'
import {
  FIRST_HASH,
  REMOVED,
  createNoteAnswers,
  getWrittenHash,
} from '@/shared/testing/noteAnswers'
import { createNoteApi } from '../api/notes'
import { createOpenNote } from './createOpenNote'

const LIST = 'Shopping list.md'
const SAVED = { ok: true, value: null }

async function openList(text: string, path: MaybeRef<string> = LIST) {
  const core = createNoteAnswers({ [LIST]: text })
  const note = createOpenNote(createNoteApi(core.clients.notes), path)
  await note.read()
  return { core, note }
}

describe('an open note with edits that changed elsewhere', () => {
  it('is written with the text of the person over the version it was read as, not over the new one', async () => {
    const { core, note } = await openList('milk\nbread\n')
    note.prose.value = 'milk, eggs\nbread\n'

    core.setText(LIST, { body: 'milk\nbread\ntea\n', hash: 'elsewhere' })
    await note.refresh()

    expect(note.prose.value).toBe('milk, eggs\nbread\n')
    expect(core.writes).toStrictEqual([
      {
        path: LIST,
        body: 'milk, eggs\nbread\n',
        over: { prose: 'milk\nbread\n', hash: FIRST_HASH },
      },
    ])
  })

  it('is written once for each later change, over its own last save', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    core.setText(LIST, { body: 'oat milk\n', hash: 'elsewhere' })
    await note.refresh()
    core.setText(LIST, { body: 'milk, eggs\n', hash: getWrittenHash(1) })
    await note.refresh()
    expect(core.writes).toHaveLength(1)

    note.prose.value = 'milk, eggs, tea'
    core.setText(LIST, { body: 'soy milk\n', hash: 'elsewhere again' })
    await note.refresh()

    expect(core.writes).toHaveLength(2)
    expect(core.writes[1]).toStrictEqual({
      path: LIST,
      body: 'milk, eggs, tea',
      over: { prose: 'milk, eggs', hash: getWrittenHash(1) },
    })
  })

  it.each(['keep', 'keepEdits'] as const)(
    'is written with %s over the version it was read as when the change was not told yet',
    async (save) => {
      const { core, note } = await openList('milk\n')
      note.prose.value = 'milk, eggs\n'

      expect(await note[save]()).toStrictEqual(SAVED)

      expect(note.prose.value).toBe('milk, eggs\n')
      expect(core.writes).toStrictEqual([
        { path: LIST, body: 'milk, eggs\n', over: { prose: 'milk\n', hash: FIRST_HASH } },
      ])
    },
  )

  it('is written once when the note changes during a write of the edits', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs\n'
    core.writeGate.close()
    const saving = note.keepEdits()
    await vi.waitFor(() => expect(core.writeGate.getWaitingCount()).toBe(1))

    const refreshing = note.refresh()
    core.setText(LIST, { body: 'milk, eggs\n', hash: getWrittenHash(1) })
    core.writeGate.open()
    await refreshing

    expect(await saving).toStrictEqual(SAVED)
    expect(core.writes).toHaveLength(1)
    expect(note.prose.value).toBe('milk, eggs\n')
  })

  it('is written over the version before the change when it is typed in while the change is being read', async () => {
    const { core, note } = await openList('milk\n')
    core.setText(LIST, { body: 'oat milk\n', hash: 'elsewhere' })
    core.readGate.close()
    const refreshing = note.refresh()
    await vi.waitFor(() => expect(core.readGate.getWaitingCount()).toBe(1))
    note.prose.value = 'milk, eggs\n'
    core.readGate.open()
    await refreshing

    expect(note.prose.value).toBe('milk, eggs\n')
    expect(core.writes).toStrictEqual([
      { path: LIST, body: 'milk, eggs\n', over: { prose: 'milk\n', hash: FIRST_HASH } },
    ])
  })

  it('is not written again when the change is its own last save', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    await note.keep()
    note.prose.value = 'milk, eggs, tea'

    core.setText(LIST, { body: 'milk, eggs\n', hash: getWrittenHash(1) })
    await note.refresh()

    expect(note.prose.value).toBe('milk, eggs, tea')
    expect(core.writes).toHaveLength(1)
  })

  it('shows the text of the person after its save, without the line break the core adds', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    await note.keepExisting()

    core.setText(LIST, { body: 'milk, eggs\n', hash: 'with links' })
    await note.refresh()
    expect(note.prose.value).toBe('milk, eggs')
    expect(note.hasEdits()).toBe(false)
    note.prose.value = 'milk, eggs, tea'
    await note.keepExisting()

    expect(core.writes[1]).toStrictEqual({
      path: LIST,
      body: 'milk, eggs, tea',
      over: { prose: 'milk, eggs', hash: 'with links' },
    })
  })

  it.each(['keep', 'keepEdits'] as const)(
    'is made again with %s when it was removed, with the text of the person',
    async (save) => {
      const { core, note } = await openList('milk\n')
      note.prose.value = 'milk, eggs\n'
      core.setText(LIST, REMOVED)
      await note.refresh()
      expect(note.prose.value).toBe('milk, eggs\n')
      expect(core.writes).toStrictEqual([])
      core.answerWrite.mockReturnValueOnce(REMOVED)

      expect(await note[save]()).toStrictEqual(SAVED)

      expect(core.writes).toStrictEqual([
        { path: LIST, body: 'milk, eggs\n', over: { prose: 'milk\n', hash: FIRST_HASH } },
        { path: LIST, body: 'milk, eggs\n', over: null },
      ])
    },
  )

  it('is written at its new path, over the version it was read as, when the rename arrives during the save', async () => {
    const path = ref(LIST)
    const { core, note } = await openList('milk\n', path)
    note.prose.value = 'milk, eggs\n'
    core.writeGate.close()
    core.answerWrite.mockReturnValueOnce(REMOVED)
    const saving = note.keep()
    await vi.waitFor(() => expect(core.writeGate.getWaitingCount()).toBe(1))
    path.value = 'Food.md'
    core.writeGate.open()

    expect(await saving).toStrictEqual(SAVED)

    const over = { prose: 'milk\n', hash: FIRST_HASH }
    expect(core.writes).toStrictEqual([
      { path: LIST, body: 'milk, eggs\n', over },
      { path: 'Food.md', body: 'milk, eggs\n', over },
    ])
  })

  it('stays with the text of the person when the core rejects the text', async () => {
    const { core, note } = await openList('milk\n')
    core.answerWrite.mockReturnValue({ error: NOTE_ERROR_CODE.BODY_UNWRITABLE })
    note.prose.value = '---\nmilk, eggs\n'
    core.setText(LIST, { body: 'milk\nbread\n', hash: 'elsewhere' })
    await note.refresh()

    expect((await note.keepEdits()).ok).toBe(false)

    expect(note.prose.value).toBe('---\nmilk, eggs\n')
    const over = { prose: 'milk\n', hash: FIRST_HASH }
    expect(core.writes.map((one) => one.over)).toStrictEqual([over, over])
  })
})

describe('an open note whose save got no answer', () => {
  async function openWithLostAnswer() {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs'
    core.answerWrite.mockImplementationOnce(() => {
      throw createLostConnection('the connection was lost')
    })
    await expect(note.keepEdits()).rejects.toThrow()
    return { core, note }
  }

  const TAKEN = { body: 'milk, eggs\n', hash: getWrittenHash(1) }

  it('is written over the text of the lost save when the core took it', async () => {
    const { core, note } = await openWithLostAnswer()
    core.setText(LIST, TAKEN)

    note.prose.value = 'milk, eggs, tea'
    expect(await note.keepEdits()).toStrictEqual(SAVED)

    expect(core.writes[1]).toStrictEqual({
      path: LIST,
      body: 'milk, eggs, tea',
      over: { prose: TAKEN.body, hash: TAKEN.hash },
    })
  })

  it('is written again when the person went back to the text before it', async () => {
    const { core, note } = await openWithLostAnswer()
    core.setText(LIST, TAKEN)

    note.prose.value = 'milk\n'
    await note.refresh()

    expect(note.prose.value).toBe('milk\n')
    expect(core.writes).toHaveLength(2)
    expect(core.writes[1]).toStrictEqual({
      path: LIST,
      body: 'milk\n',
      over: { prose: TAKEN.body, hash: TAKEN.hash },
    })
  })

  it('is not written while the note cannot be read, since the text of the person can be in it', async () => {
    const { core, note } = await openWithLostAnswer()
    core.setText(LIST, { error: NOTE_ERROR_CODE.UNREADABLE })

    note.prose.value = 'milk, eggs, tea'
    expect((await note.keepExisting()).ok).toBe(false)
    expect(core.writes).toHaveLength(1)
    core.setText(LIST, TAKEN)
    expect(await note.keepExisting()).toStrictEqual(SAVED)

    expect(core.writes[1]?.over).toStrictEqual({ prose: TAKEN.body, hash: TAKEN.hash })
  })

  it('is written over the version before it when another change came after it', async () => {
    const { core, note } = await openWithLostAnswer()
    core.setText(LIST, { body: 'oat milk\n', hash: 'elsewhere' })

    expect(await note.keepEdits()).toStrictEqual(SAVED)

    expect(core.writes[1]).toStrictEqual({
      path: LIST,
      body: 'milk, eggs',
      over: { prose: 'milk\n', hash: FIRST_HASH },
    })
  })
})

describe('an open note whose save must find the note', () => {
  it('is an error when the note was removed, and the note is not made again', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs\n'
    core.answerWrite.mockReturnValue(REMOVED)

    expect((await note.keepExisting()).ok).toBe(false)

    expect(core.writes).toHaveLength(1)
    expect(note.prose.value).toBe('milk, eggs\n')
  })

  it('writes the edits once', async () => {
    const { core, note } = await openList('milk\n')
    note.prose.value = 'milk, eggs\n'

    expect(await note.keepExisting()).toStrictEqual(SAVED)
    await note.keepExisting()

    expect(core.writes).toStrictEqual([
      { path: LIST, body: 'milk, eggs\n', over: { prose: 'milk\n', hash: FIRST_HASH } },
    ])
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

    expect(core.writes).toStrictEqual([])
  })

  it('is not made again when it was removed', async () => {
    const { core, note } = await openList('milk\n')
    core.setText(LIST, REMOVED)
    await note.refresh()

    expect(await note.keep()).toStrictEqual(SAVED)

    expect(core.writes).toStrictEqual([])
  })
})
