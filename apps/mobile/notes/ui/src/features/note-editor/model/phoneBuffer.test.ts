import { browserTimer } from '@numen/mobile-ui'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createPhoneNoteBuffer } from './phoneBuffer'
import { createNoteEditor } from './createNoteEditor'

function createViews() {
  let vault = 'lake'
  const readNote = vi.fn().mockResolvedValue({ ok: true, value: { prose: 'First', stamp: null } })
  const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
  const views = createPhoneNoteBuffer({ readNote, writeNote }, browserTimer, () => vault)
  return {
    ...views,
    readNote,
    writeNote,
    switchVault: () => {
      vault = 'river'
    },
  }
}

describe('mounted note views on the phone', () => {
  it('opens the target of an embed with unsaved text while the previous view closes', async () => {
    const { buffer, openNote, readNote, writeNote } = createViews()
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Edited inside the embed')
    const closing = buffer.close('embed')
    const page = createNoteEditor({
      notes: { openNote, readNote, writeNote },
      path: 'Water.md',
      timer: browserTimer,
      onClose: vi.fn(),
      onFailure: vi.fn(),
    })
    page.open()
    await flushPromises()
    expect(page.prose.value).toBe('Edited inside the embed')
    expect(readNote).toHaveBeenCalledTimes(1)
    expect(await closing).toBe(true)
    page.setProse('Edited on the page')
    buffer.open('next', 'Water.md')
    expect(buffer.getOpenNote('next').body).toBe('Edited on the page')
    page.stop()
    expect(await buffer.close('next')).toBe(true)
    expect(writeNote).toHaveBeenLastCalledWith('Water.md', 'Edited on the page', {
      prose: 'Edited inside the embed',
      stamp: null,
    })
  })

  it('shares pending text and saves once when the last view closes', async () => {
    const { buffer, readNote, writeNote } = createViews()
    buffer.open('one', 'Water.md')
    buffer.open('two', 'Water.md')
    await flushPromises()
    expect(readNote).toHaveBeenCalledTimes(1)
    buffer.setBody('one', 'New text')
    expect(buffer.getOpenNote('two').body).toBe('New text')
    await buffer.close('one')
    await buffer.close('two')
    expect(writeNote).toHaveBeenCalledTimes(1)
    expect(writeNote).toHaveBeenCalledWith('Water.md', 'New text', { prose: 'First', stamp: null })
  })

  it('keeps pending text out of a different vault', async () => {
    const { buffer, switchVault, writeNote } = createViews()
    buffer.open('one', 'Water.md')
    await flushPromises()
    buffer.setBody('one', 'New text')
    switchVault()
    expect(await buffer.close('one')).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()
    expect(buffer.getOpenNote('one').body).toBe('New text')
    buffer.discard('one')
  })

  it('only replaces the shared draft once the file has been read successfully', async () => {
    const { buffer, readNote, writeNote } = createViews()
    buffer.open('one', 'Water.md')
    buffer.open('two', 'Water.md')
    await flushPromises()
    buffer.setBody('one', 'Draft')
    readNote.mockResolvedValueOnce({ ok: false, error: 'Unreadable' })
    buffer.take('one')
    await flushPromises()
    expect(buffer.getOpenNote('two').body).toBe('Draft')
    expect(buffer.hasUnsavedText('two')).toBe(true)

    buffer.take('one')
    await flushPromises()
    expect(buffer.getOpenNote('two').body).toBe('First')
    expect(buffer.hasUnsavedText('two')).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()
    buffer.discard('one')
    buffer.discard('two')
  })
})
