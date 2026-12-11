/**
 * What the phone shows for a note the core rejected, and what it writes back.
 */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { IonButton } from '@ionic/vue'
import type { NoteApi } from '@/entities/note'
import { NoteHarness } from '../../testing/NoteHarness'

type NoteStore = Pick<NoteApi, 'readNote' | 'writeNote'>

const createNotes = (calls: Partial<NoteStore>): NoteStore => ({
  readNote: vi.fn().mockResolvedValue({ ok: true, value: { prose: '', stamp: null } }),
  writeNote: vi.fn().mockResolvedValue({ ok: true, value: null }),
  ...calls,
})

const READ_FAILED = 'not found'
const WRITE_FAILED = 'changed elsewhere'

describe('NoteSheet error handling', () => {
  it('emits error and closes when readNote fails', async () => {
    const notes = createNotes({
      readNote: vi.fn().mockResolvedValue({ ok: false, error: READ_FAILED }),
    })
    const sheet = mount(NoteHarness, {
      props: { notes, path: 'Gone.md' },
      attachTo: document.body,
    })
    await flushPromises()

    expect(sheet.emitted('error')).toStrictEqual([[READ_FAILED]])
    expect(sheet.emitted('close')).toHaveLength(1)

    sheet.unmount()
  })

  it('emits error and stays open when writeNote fails', async () => {
    const notes = createNotes({
      readNote: vi
        .fn()
        .mockResolvedValue({ ok: true, value: { prose: 'One line.\n', stamp: null } }),
      writeNote: vi.fn().mockResolvedValue({ ok: false, error: WRITE_FAILED }),
    })
    const sheet = mount(NoteHarness, {
      props: { notes, path: 'Kept.md' },
      attachTo: document.body,
    })
    await flushPromises()

    await sheet.get('[data-testid="keep"]').trigger('click')
    await flushPromises()

    expect(sheet.emitted('error')).toStrictEqual([[WRITE_FAILED]])
    expect(sheet.emitted('close')).toBeUndefined()

    sheet.unmount()
  })
})

describe('NoteSheet editing', () => {
  it('writes the typed text against the baseline from readNote', async () => {
    const stamp = { path: 'Kept.md', size: 10n, mtime: 1n }
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const notes = createNotes({
      readNote: vi.fn().mockResolvedValue({ ok: true, value: { prose: 'One line.\n', stamp } }),
      writeNote,
    })
    const sheet = mount(NoteHarness, {
      props: { notes, path: 'Kept.md' },
      attachTo: document.body,
    })

    expect(sheet.get('textarea').element.value).toBe('')
    expect(sheet.get('textarea').element.readOnly).toBe(true)

    await flushPromises()

    expect(sheet.get('textarea').element.readOnly).toBe(false)
    expect(document.activeElement).toBe(sheet.get('textarea').element)
    expect(sheet.get('textarea').element.value).toBe('One line.\n')
    await sheet.get('textarea').setValue('Two lines.\n')
    await sheet.get('[data-testid="keep"]').trigger('click')
    await flushPromises()

    expect(writeNote).toHaveBeenCalledWith('Kept.md', 'Two lines.\n', {
      prose: 'One line.\n',
      stamp,
    })
    expect(sheet.emitted('close')).toHaveLength(1)

    sheet.unmount()
  })

  it('disables Keep while the note is reading and enables it once read', async () => {
    let finishRead: (answer: Awaited<ReturnType<NoteApi['readNote']>>) => void = () => undefined
    const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
    const notes = createNotes({
      readNote: vi.fn(
        () =>
          new Promise<Awaited<ReturnType<NoteApi['readNote']>>>((resolve) => {
            finishRead = resolve
          }),
      ),
      writeNote,
    })
    const sheet = mount(NoteHarness, {
      props: { notes, path: 'Kept.md' },
      attachTo: document.body,
    })
    const keepButton = () =>
      sheet
        .findAllComponents(IonButton)
        .find((button) => button.attributes('data-testid') === 'keep')

    expect(keepButton()?.props('disabled')).toBe(true)

    finishRead({ ok: true, value: { prose: 'One line.\n', stamp: null } })
    await flushPromises()

    expect(keepButton()?.props('disabled')).toBe(false)

    sheet.unmount()
  })
})
