/**
 * The text file of a tab, read and written through a real editor over a vault held in memory. Only the
 * vault is a stand-in.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { undo } from '@codemirror/commands'
import {
  asFailure,
  isUnsavedBuffersError,
  type FileFailure,
} from '@numen/plugin-sdk'
import { createDisk, holdNextRead, type Disk } from '../../testing/disk'
import { createTextView, type TextView } from './createTextView'
import { useTextFile } from './useTextFile'

const PATH = 'lists/todo.txt'

let parent: HTMLElement | null = null
let views: TextView[] = []

afterEach(() => {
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

/** The next write the file refuses with `failure`. */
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

  it('shows no failure of a read that the person replaces by taking the file', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('unreachable'))
    const file = useTextFile(PATH, disk.files)
    await file.open(() => null)
    expect(file.failure.value).toBe('unreachable')

    await file.takeFile()

    expect(file.failure.value).toBeNull()
    expect(file.conflict.value).toBeNull()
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
    expect(file.conflict.value).toBeNull()
  })

  it('is checked against the vault when the write is done, not while it goes on', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const write = disk.files.writeText.getMockImplementation()!
    let finish!: () => void
    disk.files.writeText.mockImplementationOnce(
      (path, text, baseline) =>
        new Promise((resolve) => {
          finish = () => resolve(write(path, text, baseline))
        }),
    )
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))

    const checking = file.checkDisk()
    await flushPromises()
    expect(disk.files.readText).toHaveBeenCalledTimes(1)
    finish()
    await checking

    await vi.waitFor(() => expect(disk.files.readText).toHaveBeenCalledTimes(2))
    expect(shown.document.getText()).toBe('ab')
  })

  it('checks the vault once for each change that came while a write went on', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const write = disk.files.writeText.getMockImplementation()!
    let finish!: () => void
    disk.files.writeText.mockImplementationOnce(
      (path, text, baseline) =>
        new Promise((resolve) => {
          finish = () => resolve(write(path, text, baseline))
        }),
    )
    const { file, shown } = await open(disk)
    typeAtEnd(shown, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    await file.checkDisk()
    finish()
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
    expect(file.conflict.value).toBeNull()
  })

  it('shows no failure of a read that cannot say the file is gone', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('unreachable'))

    await file.checkDisk()

    expect(file.conflict.value).toBeNull()
    expect(shown.document.getText()).toBe('Milk\n')
  })

  it('shows the failure of the read that follows a write the file refuses as changed', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    failNextWrite(disk, 'changed')
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('unreachable'))

    typeAtEnd(shown, 'Bread\n')

    await vi.waitFor(() => expect(file.failure.value).toBe('unreachable'))
    expect(file.conflict.value).toBeNull()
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

  it('shows that the file is not there where the person takes the file of a text that was removed', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.remove(PATH)
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(file.conflict.value).toBe('gone'))
    const failure = getFailure(await catchFlush(file))

    await failure.unsaved[0]!.take()

    expect(file.failure.value).toBe('notFound')
    expect(shown.document.getText()).toBe('Milk\nBread\n')
  })
})

describe('a text file changed on disk while its tab has text that is not written', () => {
  const openUnwritten = async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const opened = await open(disk)
    failNextWrite(disk, 'readOnly')
    typeAtEnd(opened.shown, 'Bread\n')
    await vi.waitFor(() => expect(opened.file.failure.value).toBe('readOnly'))
    disk.change(PATH, 'Milk\nTea\n')
    await opened.file.checkDisk()
    return { disk, ...opened }
  }

  it('pauses saving and keeps the text of the tab when the vault tells of the change', async () => {
    const { file, shown } = await openUnwritten()

    expect(file.conflict.value).toBe('stale')
    expect(shown.document.getText()).toBe('Milk\nBread\n')
  })

  it('reads the file no more while saving is paused', async () => {
    const { disk, file } = await openUnwritten()
    const reads = disk.files.readText.mock.calls.length

    await file.checkDisk()

    expect(disk.files.readText).toHaveBeenCalledTimes(reads)
  })

  it('writes nothing when the window quits, until the person keeps the text', async () => {
    const { disk, file } = await openUnwritten()
    const writes = disk.files.writeText.mock.calls.length

    const failure = getFailure(await catchFlush(file))

    expect(failure.unsaved.map((one) => one.name)).toStrictEqual([PATH])
    expect(disk.files.writeText).toHaveBeenCalledTimes(writes)
  })

  it('writes nothing when the tab closes, and keeps the text for the quit', async () => {
    const { disk, file } = await openUnwritten()
    const writes = disk.files.writeText.mock.calls.length

    await expect(file.buffer.release()).resolves.toBe(false)

    expect(disk.files.writeText).toHaveBeenCalledTimes(writes)
  })

  it('writes nothing when the person keeps a text that is the text the tab read', async () => {
    const { disk, file, shown } = await openUnwritten()
    undo(shown.view)
    const writes = disk.files.writeText.mock.calls.length

    await file.keepMine()

    expect(shown.document.getText()).toBe('Milk\n')
    expect(disk.files.writeText).toHaveBeenCalledTimes(writes)
    expect(disk.getText(PATH)).toBe('Milk\nTea\n')
  })

  it('shows the disk version a tab that was closed asked for, so the quit has nothing left to write', async () => {
    const { disk, file } = await openUnwritten()
    await file.buffer.release()
    const writes = disk.files.writeText.mock.calls.length
    const failure = getFailure(await catchFlush(file))

    await failure.unsaved[0]!.take()

    await expect(file.buffer.flush()).resolves.toBeUndefined()
    expect(disk.files.writeText).toHaveBeenCalledTimes(writes)
  })

  it('shows the disk version it read when the person takes it, and reads nothing more', async () => {
    const { disk, file, shown } = await openUnwritten()
    disk.change(PATH, 'Milk\nCoffee\n')
    const reads = disk.files.readText.mock.calls.length

    await file.takeFile()

    expect(shown.document.getText()).toBe('Milk\nTea\n')
    expect(disk.files.readText).toHaveBeenCalledTimes(reads)
  })

  it('does not overwrite a newer disk version when the person keeps the text', async () => {
    const { disk, file } = await openUnwritten()
    disk.change(PATH, 'Milk\nCoffee\n')

    await file.keepMine()

    expect(disk.getText(PATH)).toBe('Milk\nCoffee\n')
    expect(file.conflict.value).toBe('stale')
  })
})

describe('a text file removed from the vault while its tab is open', () => {
  it('keeps the tab as gone, and the quit stops on it, when the tab has no typed text', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file } = await open(disk)
    disk.remove(PATH)

    await file.checkDisk()

    expect(file.conflict.value).toBe('gone')
    await expect(file.buffer.release()).resolves.toBe(false)
    const failure = getFailure(await catchFlush(file))
    expect(failure.unsaved.map((one) => one.name)).toStrictEqual([PATH])
  })

  it('shows the file again when it is back and the person takes it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { file, shown } = await open(disk)
    disk.remove(PATH)
    typeAtEnd(shown, 'Bread\n')
    await vi.waitFor(() => expect(file.conflict.value).toBe('gone'))
    disk.change(PATH, 'Milk\nBack\n')

    const failure = getFailure(await catchFlush(file))
    await failure.unsaved[0]!.take()

    expect(shown.document.getText()).toBe('Milk\nBack\n')
    expect(file.conflict.value).toBeNull()
  })
})
