import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asFailure } from '@numen/result'
import { getWriteDelay } from '@numen/ui'
import { createTextFile } from '@/testing/textFile'
import { createOpenBuffers } from './openBuffers'

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

const settle = () => vi.advanceTimersByTimeAsync(0)

const waitForSave = () => vi.advanceTimersByTimeAsync(getWriteDelay(0, 0))

const openFile = async (contents: Readonly<Record<string, string>> = { 'Tides.txt': 'one' }) => {
  const file = createTextFile(contents)
  const buffers = createOpenBuffers()
  const onClosed = vi.fn()
  const buffer = buffers.open({
    path: 'Tides.txt',
    editor: file.editor,
    getName: (path) => path,
    onClosed,
  })
  await settle()
  const type = (text: string) => {
    file.type(text)
    buffer.recordEdit()
  }
  return { ...file, buffers, buffer, onClosed, type }
}

describe('the text of an open file', () => {
  it('is put on screen once, when the file is read', async () => {
    const { buffer, shown } = await openFile()

    expect(shown).toStrictEqual(['one'])
    expect(buffer.state.value).toStrictEqual({
      path: 'Tides.txt',
      status: 'clean',
      error: null,
      hasUnsavedText: false,
    })
  })

  it('is asked for when it is written, and not at every edit', async () => {
    const file = createTextFile({ 'Tides.txt': 'one' })
    const getText = vi.fn(file.editor.getText)
    const buffer = createOpenBuffers().open({
      path: 'Tides.txt',
      editor: { ...file.editor, getText },
      getName: (path) => path,
    })
    await settle()

    file.type('one t')
    buffer.recordEdit()
    file.type('one two')
    buffer.recordEdit()
    expect(buffer.state.value.status).toBe('unsaved')
    expect(getText).not.toHaveBeenCalled()

    await waitForSave()
    expect(getText).toHaveBeenCalled()
    expect(file.files.get('Tides.txt')).toBe('one two')
  })

  it('includes an edit the editor made during a write, in the next write', async () => {
    const { buffer, files, type } = await openFile()

    type('one two')
    buffer.save()
    type('one two three')
    await buffer.flush()

    expect(files.get('Tides.txt')).toBe('one two three')
    expect(buffer.state.value.status).toBe('clean')
  })

  it('is not written when the person went back to the text of the file', async () => {
    const { answerWrites, buffer, type } = await openFile()
    const write = vi.fn(() => asFailure('tooLarge'))
    answerWrites(write)

    type('one two')
    type('one')
    await waitForSave()

    expect(write).not.toHaveBeenCalled()
    expect(buffer.state.value.status).toBe('clean')
  })
})

describe('a file that changes on disk while the editor cannot take a new text', () => {
  const changeWhileComposing = async () => {
    const opened = await openFile()
    opened.setComposing(true)
    opened.files.set('Tides.txt', 'theirs')
    opened.buffers.applyPathChanges(['Tides.txt'])
    await settle()
    return opened
  }

  it('is shown a moment after the editor can', async () => {
    const { buffer, getScreenText, setComposing } = await changeWhileComposing()
    expect(getScreenText()).toBe('one')

    setComposing(false)
    await vi.advanceTimersByTimeAsync(200)

    expect(getScreenText()).toBe('theirs')
    expect(buffer.state.value.status).toBe('clean')
  })

  it('is written over by the text the person composed', async () => {
    const { files, setComposing, shown, type } = await changeWhileComposing()

    type('one two')
    setComposing(false)
    await waitForSave()

    expect(files.get('Tides.txt')).toBe('one two')
    expect(shown).toStrictEqual(['one'])
  })

  it('is read no more once it is closed', async () => {
    const { buffer, reads } = await changeWhileComposing()
    const before = reads.length

    expect(await buffer.close()).toBe(true)
    await vi.advanceTimersByTimeAsync(500)

    expect(reads).toHaveLength(before)
    expect(vi.getTimerCount()).toBe(0)
  })
})

describe('a file whose text could not be written', () => {
  const openFailedFile = async () => {
    const opened = await openFile()
    opened.answerWrites(() => asFailure('readOnly'))
    opened.type('one two')
    await waitForSave()
    return opened
  }

  it('shows the code of its error and is named among the unsaved', async () => {
    const { buffer, buffers } = await openFailedFile()

    expect(buffer.state.value).toStrictEqual({
      path: 'Tides.txt',
      status: 'stuck',
      error: 'readOnly',
      hasUnsavedText: true,
    })
    expect(buffers.getUnsaved().map((one) => one.name)).toStrictEqual(['Tides.txt'])
  })

  it('has nothing unsaved while the text on screen is the text of the file', async () => {
    const { buffer, type } = await openFailedFile()

    type('one')
    expect(buffer.state.value.hasUnsavedText).toBe(false)
    type('one three')
    expect(buffer.state.value.hasUnsavedText).toBe(true)
  })

  it('takes the version on disk though the editor would refuse a change', async () => {
    const { buffer, files, getScreenText, setComposing } = await openFailedFile()
    files.set('Tides.txt', 'theirs')
    setComposing(true)

    buffer.take()
    expect(getScreenText()).toBe('one')
    expect(buffer.state.value.hasUnsavedText).toBe(false)

    setComposing(false)
    await settle()
    expect(getScreenText()).toBe('theirs')
  })

  it('stays open at a close and goes at a discard, which tells of it once', async () => {
    const { buffer, buffers, files, onClosed } = await openFailedFile()
    expect(await buffer.close()).toBe(false)
    expect(onClosed).not.toHaveBeenCalled()

    buffer.discard()
    buffer.discard()

    expect(onClosed).toHaveBeenCalledOnce()
    expect(buffers.getUnsaved()).toStrictEqual([])
    expect(await buffer.close()).toBe(true)
    expect(files.get('Tides.txt')).toBe('one')
  })
})
