import { browserTimer } from '@numen/mobile-ui'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createPhoneNoteBuffer } from './phoneBuffer'
import { createNoteEditor } from './createNoteEditor'

function createViews() {
  let vault = 'lake'
  const readNote = vi.fn().mockResolvedValue({ ok: true, value: { prose: 'First', stamp: null } })
  const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
  const onFailure = vi.fn()
  const views = createPhoneNoteBuffer({ readNote, writeNote }, browserTimer, () => vault, onFailure)
  return {
    ...views,
    onFailure,
    readNote,
    writeNote,
    switchVault: () => {
      vault = 'river'
    },
  }
}

describe('mounted note views on the phone', () => {
  it('retries the last write when the embedded editor closes', async () => {
    const { buffer, writeNote, onFailure } = createViews()
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Draft')
    writeNote.mockResolvedValueOnce({ ok: false, error: 'Cannot write' })
    expect(await buffer.close('embed')).toBe(true)
    expect(writeNote).toHaveBeenCalledTimes(2)
    expect(writeNote).toHaveBeenLastCalledWith('Water.md', 'Draft', { prose: 'First', stamp: null })
    expect(onFailure).not.toHaveBeenCalled()
  })

  it('reports a failed close and keeps the draft available to the next view', async () => {
    const { buffer, writeNote, onFailure } = createViews()
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Draft')
    writeNote.mockResolvedValue({ ok: false, error: 'Cannot write' })
    expect(await buffer.close('embed')).toBe(false)
    expect(onFailure).toHaveBeenCalledWith(
      expect.objectContaining({ reason: 'Water.md — Cannot write' }),
    )
    buffer.open('next', 'Water.md')
    expect(buffer.getOpenNote('next').body).toBe('Draft')
    buffer.discard('embed')
    buffer.discard('next')
  })

  it('recreates a deleted note only after explicit confirmation', async () => {
    const { buffer, writeNote } = createViews()
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Draft')
    writeNote.mockResolvedValueOnce({ ok: false, error: 'Missing', isMissing: true })
    await buffer.flushPending('embed')
    expect(buffer.getOpenNote('embed').state).toBe('gone')
    expect(writeNote).toHaveBeenCalledOnce()
    writeNote.mockResolvedValueOnce({ ok: false, error: 'Missing', isMissing: true })
    buffer.keep('embed')
    await flushPromises()
    expect(writeNote).toHaveBeenLastCalledWith('Water.md', 'Draft', null)
    expect(buffer.hasUnsavedText('embed')).toBe(false)
    await buffer.close('embed')
  })

  it('opens a replacement note separately from the draft of the deleted file', async () => {
    const { buffer, readNote, writeNote, onChange, flush } = createViews()
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Draft')
    readNote.mockResolvedValueOnce({ ok: false, error: 'Missing', isMissing: true })
    onChange({ paths: ['Water.md'] })
    await flushPromises()
    expect(buffer.getOpenNote('embed').state).toBe('gone')
    readNote.mockResolvedValue({ ok: true, value: { prose: 'Replacement', stamp: null } })
    onChange({ paths: ['Water.md'] })
    buffer.open('new', 'Water.md')
    await flushPromises()
    await flush()
    expect(buffer.getOpenNote('new').body).toBe('Replacement')
    expect(buffer.getOpenNote('embed').body).toBe('Draft')
    expect(writeNote).not.toHaveBeenCalled()
    expect(buffer.hasUnsavedText('embed')).toBe(true)
    const missing = { ok: false, error: 'Missing', isMissing: true }
    readNote.mockResolvedValue(missing)
    readNote.mockResolvedValueOnce({ ok: true, value: { prose: 'Replacement', stamp: null } })
    onChange({ paths: ['Lake.md'], renamed: [{ from: 'Water.md', to: 'Lake.md' }] })
    await flushPromises()
    await flush()
    expect(buffer.getOpenNote('new').path).toBe('Lake.md')
    expect(buffer.getOpenNote('embed')).toMatchObject({
      path: 'Water.md',
      body: 'Draft',
      state: 'gone',
    })
    expect(writeNote).not.toHaveBeenCalled()
    writeNote.mockResolvedValueOnce(missing)
    buffer.keep('embed')
    await flushPromises()
    expect(writeNote).toHaveBeenLastCalledWith('Water.md', 'Draft', null)
    expect(buffer.hasUnsavedText('embed')).toBe(false)
    await buffer.close('embed')
    await buffer.close('new')
  })

  it.each(['page', 'embed'])(
    'saves the %s draft against its original baseline after replacement',
    async (kind) => {
      const { buffer, openNote, readNote, writeNote, onChange, flush } = createViews()
      const page = kind === 'page' ? openNote('Water.md') : undefined
      if (page) await page.read()
      else {
        buffer.open('embed', 'Water.md')
        await flushPromises()
      }
      if (page) page.prose.value = 'Draft'
      else buffer.setBody('embed', 'Draft')
      readNote.mockResolvedValueOnce({ ok: false, error: 'Missing', isMissing: true })
      onChange({ paths: ['Water.md'] })
      await flushPromises()
      readNote.mockResolvedValue({ ok: true, value: { prose: 'Replacement', stamp: null } })
      buffer.open('new', 'Water.md')
      await flushPromises()
      await flush()
      expect(writeNote).not.toHaveBeenCalled()
      expect(buffer.getOpenNote('new').body).toBe('Replacement')
      if (page) {
        expect((await page.keep()).ok).toBe(true)
        page.release()
      } else {
        buffer.keep('embed')
        await flushPromises()
        expect(buffer.hasUnsavedText('embed')).toBe(false)
        await buffer.close('embed')
      }
      expect(writeNote).toHaveBeenCalledExactlyOnceWith('Water.md', 'Draft', {
        prose: 'First',
        stamp: null,
      })
      await buffer.close('new')
    },
  )

  it('keeps a missing draft when an unopened replacement moves to another path', async () => {
    const { buffer, readNote, writeNote, onChange, flush } = createViews()
    const stamp = { path: 'Water.md', hash: 'original', size: 5n, mtime: 1n }
    readNote.mockResolvedValueOnce({ ok: true, value: { prose: 'First', stamp } })
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Draft')
    readNote.mockResolvedValueOnce({ ok: false, error: 'Missing', isMissing: true })
    onChange({ paths: ['Water.md'] })
    await flushPromises()
    readNote.mockResolvedValue({
      ok: true,
      value: { prose: 'Replacement', stamp: { ...stamp, path: 'Lake.md', hash: 'replacement' } },
    })
    onChange({ paths: ['Lake.md'], renamed: [{ from: 'Water.md', to: 'Lake.md' }] })
    await flushPromises()
    await flush()
    expect(buffer.getOpenNote('embed')).toMatchObject({
      path: 'Water.md',
      body: 'Draft',
      state: 'gone',
    })
    expect(writeNote).not.toHaveBeenCalled()
    buffer.discard('embed')
  })

  it('follows a rename in both views after the original file is recreated', async () => {
    const { buffer, readNote, writeNote, onChange } = createViews()
    buffer.open('embed', 'Water.md')
    await flushPromises()
    buffer.setBody('embed', 'Draft')
    const missing = { ok: false, error: 'Missing', isMissing: true }
    writeNote.mockResolvedValueOnce(missing)
    await buffer.flushPending('embed')
    readNote.mockResolvedValue(missing)
    buffer.open('next', 'Water.md')
    await flushPromises()
    writeNote.mockResolvedValueOnce(missing)
    buffer.keep('embed')
    await flushPromises()
    expect(buffer.hasUnsavedText('embed')).toBe(false)
    readNote.mockResolvedValue({ ok: true, value: { prose: 'Draft', stamp: null } })
    onChange({ paths: ['Lake.md'], renamed: [{ from: 'Water.md', to: 'Lake.md' }] })
    await flushPromises()
    expect(buffer.getOpenNote('embed').path).toBe('Lake.md')
    expect(buffer.getOpenNote('next').path).toBe('Lake.md')
    await buffer.close('embed')
    await buffer.close('next')
  })

  it('retries a failed write with the same draft and the baseline shared by the embeds', async () => {
    const { buffer, writeNote } = createViews()
    writeNote.mockResolvedValueOnce({ ok: false, error: 'Cannot write' })
    buffer.open('one', 'Water.md')
    buffer.open('two', 'Water.md')
    await flushPromises()
    buffer.setBody('one', 'Draft')
    await buffer.flushPending('one')

    expect(buffer.getOpenNote('two')).toMatchObject({ body: 'Draft', isReadOnly: false })
    expect(buffer.getErrorMessage('two')).toBe('Cannot write')
    expect(buffer.hasUnsavedText('two')).toBe(true)
    buffer.save('two')
    await flushPromises()
    expect(writeNote).toHaveBeenCalledTimes(2)
    expect(writeNote).toHaveBeenLastCalledWith('Water.md', 'Draft', { prose: 'First', stamp: null })
    expect(buffer.getErrorMessage('one')).toBe('')
    expect(buffer.hasUnsavedText('one')).toBe(false)
    await buffer.close('one')
    await buffer.close('two')
  })

  it('keeps an embed read-only until a retry reads the original text', async () => {
    const { buffer, readNote, writeNote } = createViews()
    readNote.mockResolvedValueOnce({ ok: false, error: 'Cannot read' })
    buffer.open('embed', 'Water.md')
    await flushPromises()
    expect(buffer.getOpenNote('embed').isReadOnly).toBe(true)
    expect(buffer.getErrorMessage('embed')).toBe('Cannot read')
    buffer.setBody('embed', 'Draft')
    buffer.save('embed')
    buffer.save('embed')
    await flushPromises()
    expect(readNote).toHaveBeenCalledTimes(2)
    expect(writeNote).not.toHaveBeenCalled()
    expect(buffer.getErrorMessage('embed')).toBe('')
    expect(buffer.getOpenNote('embed')).toMatchObject({ body: 'First', isReadOnly: false })
    await buffer.close('embed')
  })

  it('retries a failed read on opening the embedded note in a second view', async () => {
    const { buffer, openNote, readNote } = createViews()
    readNote.mockRejectedValueOnce(new Error('Unavailable'))
    buffer.open('embed', 'Water.md')
    await flushPromises()
    const page = openNote('Water.md')
    expect(await page.read()).toEqual({ ok: true, value: null })
    expect(readNote).toHaveBeenCalledTimes(2)
    expect(buffer.getOpenNote('embed')).toMatchObject({ body: 'First', isReadOnly: false })
    page.release()
    await buffer.close('embed')
  })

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
