/**
 * The text file of a tab, read and written through a real editor over a vault held in memory. Only the
 * vault is a stand-in.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { undo } from '@codemirror/commands'
import { asFailure, isUnsavedBuffersError, type FileFailure } from '@numen/plugin-sdk'
import { createDisk, holdNextRead, holdNextWrite, type Disk } from '../../testing/disk'
import { createTextView, type TextView } from './createTextView'
import { useTextFile } from './useTextFile'

const PATH = 'lists/todo.txt'

let parent: HTMLElement | null = null
let views: TextView[] = []

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  for (const one of views) one.destroy()
  views = []
  parent?.remove()
  parent = null
})

const typeAtEnd = ({ view }: TextView, text: string) =>
  view.dispatch({ changes: { from: view.state.doc.length, insert: text } })

const open = async (disk: Disk) => {
  const file = useTextFile(PATH, disk.files)
  parent = document.createElement('div')
  document.body.append(parent)
  await file.open((text) => {
    const one = createTextView(parent!, text, undefined, file.edit)
    views.push(one)
    return one.document
  })
  const shown = views.at(-1)
  if (!shown) throw new Error('no editor drawn')
  return { file, shown }
}

const getFailure = (error: unknown) => {
  if (!isUnsavedBuffersError(error)) throw new Error(`the quit went on with ${String(error)}`)
  return error
}

const catchFlush = (file: Awaited<ReturnType<typeof open>>['file']) =>
  file.buffer.flush().then(
    () => null,
    (error: unknown) => error,
  )

const failNextWrite = (disk: Disk, failure: FileFailure) =>
  disk.files.writeText.mockResolvedValueOnce(asFailure<FileFailure>(failure))

describe('a text file that was not opened', () => {
  it('keeps what failed it when the vault changes', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('notText'))
    const file = useTextFile(PATH, disk.files)
    await file.open(() => null)
    expect(file.failure.value).toBe('notText')

    await file.checkDisk()

    expect(file.failure.value).toBe('notText')
    expect(disk.files.readText).toHaveBeenCalledTimes(1)
  })

  it('follows no changes of the file where no editor was shown for it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const file = useTextFile(PATH, disk.files)
    await file.open(() => null)

    await file.checkDisk()

    expect(disk.files.readText).toHaveBeenCalledTimes(1)
  })

  it('has nothing to write when the window quits or the tab closes', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const file = useTextFile(PATH, disk.files)

    await expect(file.buffer.release()).resolves.toBe(true)
    await expect(file.buffer.flush()).resolves.toBeUndefined()
    expect(disk.files.writeText).not.toHaveBeenCalled()
  })
})

describe('a text file with line breaks of any kind', () => {
  it.each([
    ['Windows breaks', 'Milk\r\nBread\r\nEggs\r\n'],
    ['old Mac breaks', 'Milk\rBread\rEggs\r'],
    ['breaks of all kinds', 'Milk\r\nBread\rEggs\n'],
  ])('is not written again as it is, where it has %s', async (_kind, text) => {
    const disk = createDisk({ [PATH]: text })
    const { file } = await open(disk)

    await file.buffer.flush()

    expect(disk.files.writeText).not.toHaveBeenCalled()
  })
})

describe('a text file that is written', () => {
  it('asks the vault to read it again only where a change of the vault names it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)

    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))
    await flushPromises()

    expect(disk.files.readText).toHaveBeenCalledTimes(1)
    expect(file.isGone.value).toBe(false)
  })

  it('is checked against the vault when the write is done, not while it goes on', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const finishWrite = holdNextWrite(disk)
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))

    const checking = file.checkDisk()
    await flushPromises()
    expect(disk.files.readText).toHaveBeenCalledTimes(1)
    finishWrite()
    await checking

    await vi.waitFor(() => expect(disk.files.readText).toHaveBeenCalledTimes(2))
    expect(shown.document.getText()).toBe('ab')
  })

  it('checks the vault once for each change that arrived while a write went on', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const finishWrite = holdNextWrite(disk)
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    await file.checkDisk()
    finishWrite()
    await vi.waitFor(() => expect(disk.files.readText).toHaveBeenCalledTimes(2))

    typeAtEnd(shown, 'c')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('abc'))
    await flushPromises()

    expect(disk.files.readText).toHaveBeenCalledTimes(2)
  })

  it('keeps the place of the cursor when a change of the vault is its own write', async () => {
    const disk = createDisk({ [PATH]: 'Milk\nBread\n' })
    const { file, shown } = await open(disk)
    shown.view.dispatch({ selection: { anchor: 3 } })
    typeAtEnd(shown, 'Eggs\n')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\nEggs\n'))
    await flushPromises()

    await file.checkDisk()

    expect(shown.view.state.selection.main.anchor).toBe(3)
  })

  it('shows no read that started before a write and answers after it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    const answerFirst = holdNextRead(disk)
    const answerSecond = holdNextRead(disk)
    const firstCheck = file.checkDisk()
    const secondCheck = file.checkDisk()
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))

    answerFirst()
    await firstCheck
    answerSecond()
    await secondCheck

    expect(shown.document.getText()).toBe('Milk\nBread\n')
    expect(file.isGone.value).toBe(false)
  })

  it('shows no read that answers after a later read', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    const answerFirst = holdNextRead(disk)
    disk.change(PATH, 'Tea\n')
    const firstCheck = file.checkDisk()
    disk.change(PATH, 'Coffee\n')
    await file.checkDisk()

    answerFirst()
    await firstCheck

    expect(shown.document.getText()).toBe('Coffee\n')
  })

  it('makes no conflict copy of a change of the vault that the tab shows', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.change(PATH, 'Tea\n')
    await file.checkDisk()

    typeAtEnd(shown, 'Coffee\n')
    await file.buffer.flush()

    expect(disk.getText(PATH)).toBe('Tea\nCoffee\n')
    expect(disk.copies).toStrictEqual([])
  })

  it('shows no failure of a read that cannot say the file is gone', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('unreachable'))

    await file.checkDisk()

    expect(file.isGone.value).toBe(false)
    expect(shown.document.getText()).toBe('Milk\n')
  })

  it('shows a change that arrives while a word is composed once the word is complete', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    shown.view.contentDOM.dispatchEvent(new CompositionEvent('compositionstart'))
    disk.change(PATH, 'Tea\n')

    await file.checkDisk()
    await vi.advanceTimersByTimeAsync(1000)
    expect(shown.document.getText()).toBe('Milk\n')

    shown.view.contentDOM.dispatchEvent(new CompositionEvent('compositionend'))
    await vi.advanceTimersByTimeAsync(1000)
    expect(shown.document.getText()).toBe('Tea\n')
  })
})

describe('a text file that is typed into', () => {
  it('is written 800 ms after the last edit', async () => {
    const disk = createDisk({ [PATH]: '' })
    const { shown } = await open(disk)

    typeAtEnd(shown, 'Mi')
    await vi.advanceTimersByTimeAsync(700)
    typeAtEnd(shown, 'lk')
    await vi.advanceTimersByTimeAsync(700)
    expect(disk.files.writeText).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(100)

    expect(disk.files.writeText).toHaveBeenCalledTimes(1)
    expect(disk.getText(PATH)).toBe('Milk')
  })

  it('is written at least every five seconds while the edits go on', async () => {
    const disk = createDisk({ [PATH]: '' })
    const { shown } = await open(disk)

    for (let edits = 0; edits < 11; edits += 1) {
      typeAtEnd(shown, 'a')
      await vi.advanceTimersByTimeAsync(500)
    }

    expect(disk.files.writeText).toHaveBeenCalledTimes(1)
  })

  it('is written at once when the window quits', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'Bread\n')

    await file.buffer.flush()

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    await vi.advanceTimersByTimeAsync(1000)
    expect(disk.files.writeText).toHaveBeenCalledTimes(1)
  })
})

describe('a text file typed into while it is written', () => {
  it('is written again with the newest text before the window quits', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const finishWrite = holdNextWrite(disk)
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    typeAtEnd(shown, 'c')

    const quitting = file.buffer.flush()
    finishWrite()
    await quitting

    expect(disk.getText(PATH)).toBe('abc')
  })
})

describe('a text file whose write gets no answer', () => {
  const openAfterLostAnswer = async (isWritten: boolean) => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const opened = await open(disk)
    disk.files.writeText.mockImplementationOnce(async (path, text) => {
      if (isWritten) disk.change(path, text)
      throw new Error('no transport')
    })
    typeAtEnd(opened.shown, 'Bread\n')
    await vi.waitFor(() => expect(opened.file.failure.value).toBe('unreachable'))
    return { disk, ...opened }
  }

  it('gets no copy of the text of the person when the write is repeated', async () => {
    const { disk, file, shown } = await openAfterLostAnswer(true)

    typeAtEnd(shown, 'Eggs\n')
    await file.buffer.flush()

    expect(disk.getText(PATH)).toBe('Milk\nBread\nEggs\n')
    expect(disk.copies).toStrictEqual([])
  })

  it('gets the text the person went back to', async () => {
    const { disk, file, shown } = await openAfterLostAnswer(true)

    undo(shown.view)
    await file.buffer.flush()

    expect(disk.getText(PATH)).toBe('Milk\n')
    expect(disk.copies).toStrictEqual([])
  })

  it('keeps a version another program wrote before the write is repeated', async () => {
    const { disk, file } = await openAfterLostAnswer(false)
    disk.change(PATH, 'Tea\n')

    await file.buffer.flush()

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    expect(disk.copies).toStrictEqual(['Tea\n'])
  })
})

describe('a text file whose write fails', () => {
  it('shows that the file is not reachable where the write itself fails', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.files.writeText.mockRejectedValueOnce(new Error('the vault is gone'))

    typeAtEnd(shown, 'Bread\n')

    await vi.waitFor(() => expect(file.failure.value).toBe('unreachable'))
  })

  it('is written when the person keeps the text the quit stopped on', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    failNextWrite(disk, 'readOnly')
    failNextWrite(disk, 'readOnly')
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(file.failure.value).toBe('readOnly'))

    const failure = getFailure(await catchFlush(file))
    await failure.unsaved[0]!.keep()

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    expect(file.failure.value).toBeNull()
  })

  it('goes back to the text last saved where the person takes the file of a text that was removed', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.remove(PATH)
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(file.isGone.value).toBe(true))
    const failure = getFailure(await catchFlush(file))

    await failure.unsaved[0]!.take()
    await flushPromises()

    expect(file.isGone.value).toBe(true)
    expect(file.hasUnsavedText.value).toBe(false)
    expect(shown.document.getText()).toBe('Milk\n')
    await expect(file.buffer.save()).resolves.toBe(true)
    expect(disk.getText(PATH)).toBeUndefined()
  })
})

describe('a text file whose tab closes while the vault does not answer', () => {
  const openUnreachableFile = async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const opened = await open(disk)
    disk.files.readText.mockRejectedValue(new Error('no transport'))
    disk.files.writeText.mockRejectedValue(new Error('no transport'))
    typeAtEnd(opened.shown, 'Bread\n')
    return { disk, ...opened }
  }

  it('keeps its text and the reason at every close', async () => {
    const { file, shown } = await openUnreachableFile()

    await expect(file.buffer.save()).resolves.toBe(false)
    await expect(file.buffer.save()).resolves.toBe(false)

    expect(file.failure.value).toBe('unreachable')
    expect(file.hasUnsavedText.value).toBe(true)
    expect(shown.document.getText()).toBe('Milk\nBread\n')
  })

  it('goes back to the text last saved when the person takes the file, and then closes', async () => {
    const { disk, file, shown } = await openUnreachableFile()
    await file.buffer.save()

    file.buffer.take()
    await flushPromises()

    expect(shown.document.getText()).toBe('Milk\n')
    expect(file.failure.value).toBeNull()
    expect(file.hasUnsavedText.value).toBe(false)
    await expect(file.buffer.save()).resolves.toBe(true)
    expect(disk.getText(PATH)).toBe('Milk\n')
  })
})

describe('a text file taken from disk while its write gets no answer', () => {
  it('closes at once, and shows the text of the write when it reaches the disk', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    const finishWrite = holdNextWrite(disk)
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))

    file.buffer.take()
    await expect(file.buffer.save()).resolves.toBe(true)
    expect(shown.document.getText()).toBe('Milk\n')
    finishWrite()
    await flushPromises()
    await file.checkDisk()

    expect(shown.document.getText()).toBe('Milk\nBread\n')
    expect(disk.files.writeText).toHaveBeenCalledTimes(1)
  })

  it('saves what is typed after it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    holdNextWrite(disk)
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    file.buffer.take()

    typeAtEnd(shown, 'Eggs\n')

    await expect(file.buffer.save()).resolves.toBe(true)
    expect(disk.getText(PATH)).toBe('Milk\nEggs\n')
  })
})

describe('a text file moved to the trash', () => {
  it('is not written by the closing of its tab', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'Bread\n')
    disk.remove(PATH)

    file.buffer.discard()

    await expect(file.buffer.release()).resolves.toBe(true)
    await vi.advanceTimersByTimeAsync(1000)
    expect(disk.files.writeText).not.toHaveBeenCalled()
  })
})

describe('a text file changed on disk while its tab has text that is not written', () => {
  const openWithTypedText = async (other: string) => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const opened = await open(disk)
    typeAtEnd(opened.shown, 'Bread\n')
    disk.change(PATH, other)
    await opened.file.checkDisk()
    return { disk, ...opened }
  }

  it('gets the text of the tab after a pause, and the other version goes to a copy', async () => {
    const { disk, file, shown } = await openWithTypedText('Milk\nTea\n')
    expect(shown.document.getText()).toBe('Milk\nBread\n')

    await vi.advanceTimersByTimeAsync(1000)

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    expect(disk.copies).toStrictEqual(['Milk\nTea\n'])
    expect(file.failure.value).toBeNull()
  })

  it('gets no copy where it has the same text', async () => {
    const { disk } = await openWithTypedText('Milk\nBread\n')

    await vi.advanceTimersByTimeAsync(1000)

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    expect(disk.copies).toStrictEqual([])
  })

  it('gets the text of the tab when the tab closes', async () => {
    const { disk, file } = await openWithTypedText('Milk\nTea\n')

    await expect(file.buffer.release()).resolves.toBe(true)

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    expect(disk.copies).toStrictEqual(['Milk\nTea\n'])
  })

  it('is followed again once the text of the tab is written', async () => {
    const { disk, file, shown } = await openWithTypedText('Milk\nTea\n')
    await vi.advanceTimersByTimeAsync(1000)
    disk.change(PATH, 'Coffee\n')

    await file.checkDisk()

    expect(shown.document.getText()).toBe('Coffee\n')
  })
})

describe('a text file removed from the vault while its tab is open', () => {
  it('keeps the tab as gone, and stops no quit and no close, when the tab has no typed text', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file } = await open(disk)
    disk.remove(PATH)

    await file.checkDisk()

    expect(file.isGone.value).toBe(true)
    expect(file.hasUnsavedText.value).toBe(false)
    await expect(file.buffer.release()).resolves.toBe(true)
    await expect(file.buffer.flush()).resolves.toBeUndefined()
  })

  it('is not made again by a write after a pause', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.remove(PATH)

    typeAtEnd(shown, 'Bread\n')
    await vi.advanceTimersByTimeAsync(1000)
    typeAtEnd(shown, 'Eggs\n')
    await vi.advanceTimersByTimeAsync(1000)

    expect(file.isGone.value).toBe(true)
    expect(disk.getText(PATH)).toBeUndefined()

    await file.keepMine()

    expect(disk.getText(PATH)).toBe('Milk\nBread\nEggs\n')
    expect(file.isGone.value).toBe(false)
  })

  it('gets the typed text when it is back, and what it has then goes to a copy', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'Bread\n')
    disk.remove(PATH)
    await file.checkDisk()
    disk.change(PATH, 'Milk\nBack\n')

    await file.checkDisk()
    expect(file.isGone.value).toBe(false)
    await vi.advanceTimersByTimeAsync(1000)

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
    expect(disk.copies).toStrictEqual(['Milk\nBack\n'])
  })

  it('is shown again when it is back and the tab has no typed text', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.remove(PATH)
    await file.checkDisk()
    disk.change(PATH, 'Milk\nBack\n')

    await file.checkDisk()

    expect(file.isGone.value).toBe(false)
    expect(shown.document.getText()).toBe('Milk\nBack\n')
  })

  it('shows the file again when it is back and the person takes it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.remove(PATH)
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(file.isGone.value).toBe(true))
    disk.change(PATH, 'Milk\nBack\n')

    const failure = getFailure(await catchFlush(file))
    await failure.unsaved[0]!.take()
    await flushPromises()

    expect(shown.document.getText()).toBe('Milk\nBack\n')
    expect(file.isGone.value).toBe(false)
  })
})
