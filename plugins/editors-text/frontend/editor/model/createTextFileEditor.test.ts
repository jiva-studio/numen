/** What the window reads and writes a text file through, over a vault held in memory and a screen without an editor. */
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { asFailure, asValue, type FileFailure, type FileText } from '@numen/plugin-sdk'
import { createDisk, type Disk } from '../../testing/disk'
import { createTextFileEditor } from './createTextFileEditor'
import { createTextScreen } from './createTextScreen'

const PATH = 'lists/todo.txt'

const createEditor = (disk: Disk) =>
  createTextFileEditor(
    disk.files,
    createTextScreen({ host: ref(null), settings: ref(undefined), onEdit: () => undefined }),
  )

const readFile = async (editor: ReturnType<typeof createEditor>): Promise<FileText> => {
  const answer = await editor.read(PATH)
  if (!answer.ok) throw new Error(`the file was not read: ${answer.error}`)
  return answer.value
}

describe('the text of a file as the window reads it', () => {
  it.each([
    ['Windows breaks', 'Milk\r\nBread\r\nEggs\r\n'],
    ['old Mac breaks', 'Milk\rBread\rEggs\r'],
    ['breaks of all kinds', 'Milk\r\nBread\rEggs\n'],
  ])('is the text on screen where the file has %s', async (_kind, text) => {
    const file = await readFile(createEditor(createDisk({ [PATH]: text })))

    expect(file.text).toBe('Milk\nBread\nEggs\n')
  })

  it('has the fingerprint its file was read with', async () => {
    const disk = createDisk({})
    const at = disk.change(PATH, 'Milk\n')

    expect(await createEditor(disk).read(PATH)).toStrictEqual(asValue({ text: 'Milk\n', at }))
  })
})

describe('a text file that is not there', () => {
  it('is not opened as an empty text, which the first edit would make a file of', async () => {
    expect(await createEditor(createDisk({})).read(PATH)).toStrictEqual(asFailure('missing'))
  })

  it('is one that was removed once its tab had read it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const editor = createEditor(disk)
    const file = await readFile(editor)
    disk.remove(PATH)

    expect(await editor.read(PATH)).toStrictEqual(asFailure('notFound'))
    expect(await editor.write(PATH, 'Bread\n', file)).toStrictEqual(asFailure('notFound'))
  })
})

describe('the line breaks of a text file that is written', () => {
  it('are the breaks the file was read with, at the first write and at the next', async () => {
    const disk = createDisk({ [PATH]: 'Milk\r\n' })
    const editor = createEditor(disk)
    const file = await readFile(editor)

    const first = await editor.write(PATH, 'Milk\nBread\n', file)
    expect(disk.getText(PATH)).toBe('Milk\r\nBread\r\n')
    if (!first.ok) throw new Error(first.error)

    await editor.write(PATH, 'Milk\nEggs\n', { text: 'Milk\nBread\n', at: first.value })
    expect(disk.getText(PATH)).toBe('Milk\r\nEggs\r\n')
  })

  it('are the breaks of the version it is written over, where a later version was read', async () => {
    const disk = createDisk({ [PATH]: 'Milk\r\n' })
    const editor = createEditor(disk)
    const file = await readFile(editor)
    disk.change(PATH, 'Tea\n')
    await readFile(editor)

    await editor.write(PATH, 'Milk\nBread\n', file)

    expect(disk.getText(PATH)).toBe('Milk\r\nBread\r\n')
  })

  it('stay as they are after a write that failed', async () => {
    const disk = createDisk({ [PATH]: 'Milk\r\n' })
    const editor = createEditor(disk)
    const file = await readFile(editor)
    disk.files.writeText.mockResolvedValueOnce(asFailure<FileFailure>('bodyUnwritable'))

    expect(await editor.write(PATH, 'Bread\n', file)).toStrictEqual(asFailure('bodyUnwritable'))
    await editor.write(PATH, 'Bread\n', file)

    expect(disk.getText(PATH)).toBe('Bread\r\n')
  })

  it('are the breaks the file had, where the removed file is made again', async () => {
    const disk = createDisk({ [PATH]: 'Milk\r\n' })
    const editor = createEditor(disk)
    await readFile(editor)
    disk.remove(PATH)

    await editor.write(PATH, 'Milk\nBread\n', null)

    expect(disk.files.writeText).toHaveBeenLastCalledWith(PATH, 'Milk\r\nBread\r\n', null)
    expect(disk.getText(PATH)).toBe('Milk\r\nBread\r\n')
  })
})

describe('the text of a write that got no answer', () => {
  it('is known by the text found in the file, whatever its line breaks', async () => {
    const disk = createDisk({ [PATH]: 'Milk\r\n' })
    const editor = createEditor(disk)

    const file = await readFile(editor)

    expect(editor.isSameText(file.text, 'Milk\n')).toBe(true)
    expect(editor.isSameText(file.text, 'Bread\n')).toBe(false)
  })
})
