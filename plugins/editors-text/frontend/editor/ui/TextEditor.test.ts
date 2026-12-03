/**
 * A text file in a Text Editor tab: the plugin as the window activates it, over host services whose
 * files are a vault held in memory. Only the vault is a stand-in; the plugin, its tab and its editor
 * are real.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { ref, type Component } from 'vue'
import { EditorView } from '@codemirror/view'
import {
  asFailure,
  isUnsavedBuffersError,
  type EditorSettings,
  type FileFailure,
  type ReaderTabState,
  type VaultFiles,
} from '@numen/plugin-sdk'
import {
  createMockBufferHost,
  createMockHostServices,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate } from '../../index'
import TextEditor from './TextEditor.vue'
import { createDisk, holdNextRead, type Disk } from '../../testing/disk'

const PATH = 'lists/todo.txt'

const createTabState = (path: string): ReaderTabState => ({
  path,
  title: path.split('/').pop() ?? path,
  selector: null,
  ranges: null,
  savePlace: () => undefined,
  reportPlace: () => undefined,
})

let wrapper: VueWrapper | null = null

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

const open = async (disk: Disk, path = PATH, hasBuffers = true) => {
  const context = createMockPluginContext({
    initialEditorSettings: { lineNumbers: false, softWrap: true },
  })
  const buffers = createMockBufferHost()
  const host = createMockHostServices({
    files: disk.files as unknown as VaultFiles,
    ...(hasBuffers ? { buffers } : {}),
  })
  activate(context, host)
  const reader = context.getRegisteredReaders().find((one) => one.id === 'text')
  if (!reader) throw new Error('the plugin registered no text reader')
  wrapper = mount(reader.component as Component, {
    props: { state: createTabState(path) },
    attachTo: document.body,
  })
  await flushPromises()
  const element = wrapper.element.querySelector('.cm-editor')
  const editor = element ? EditorView.findFromDOM(element as HTMLElement) : null
  return { editor, host, buffers, context }
}

const openEditor = async (disk: Disk, path = PATH, hasBuffers = true) => {
  const opened = await open(disk, path, hasBuffers)
  if (!opened.editor) throw new Error('no editor drawn')
  return { ...opened, editor: opened.editor }
}

const typeAtEnd = (editor: EditorView, text: string) =>
  editor.dispatch({ changes: { from: editor.state.doc.length, insert: text } })

const getAlert = () => wrapper!.find('[role="alert"]')

const getButtons = () => getAlert().findAll('button')

describe('a text file opened in the Text Editor', () => {
  it('shows the text of the file at the path of the tab', async () => {
    const disk = createDisk({ [PATH]: 'Milk\nBread\n' })

    const { editor } = await openEditor(disk)

    expect(disk.files.readText).toHaveBeenCalledWith(PATH)
    expect(editor.state.doc.toString()).toBe('Milk\nBread\n')
  })

  it('opens an empty file empty, and saves what is typed into it', async () => {
    const disk = createDisk({ [PATH]: '' })
    const { editor } = await openEditor(disk)

    typeAtEnd(editor, 'Milk')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk'))
  })

  it('shows why a file that is not text is not opened, and takes no typing', async () => {
    const disk = createDisk({})
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('notText'))

    await open(disk)

    expect(getAlert().exists()).toBe(true)
    expect(wrapper!.find('.cm-content[contenteditable="true"]').exists()).toBe(false)
    expect(disk.files.writeText).not.toHaveBeenCalled()
  })

  it('shows why a file too large for the editor is not opened, and takes no typing', async () => {
    const disk = createDisk({})
    disk.files.readText.mockResolvedValueOnce(asFailure<FileFailure>('tooLarge'))

    await open(disk)

    expect(getAlert().exists()).toBe(true)
    expect(wrapper!.find('.cm-content[contenteditable="true"]').exists()).toBe(false)
    expect(disk.files.writeText).not.toHaveBeenCalled()
  })
})

describe('the settings of the editor changed while a text file is open', () => {
  it('show the line numbers and stop wrapping long lines when the person asks for that', async () => {
    const disk = createDisk({ [PATH]: 'Milk\nBread\n' })
    const { context } = await openEditor(disk)
    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(false)
    expect(wrapper!.find('.cm-content.cm-lineWrapping').exists()).toBe(true)

    context.setEditorSettings({ lineNumbers: true, softWrap: false })
    await flushPromises()

    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(true)
    expect(wrapper!.find('.cm-content.cm-lineWrapping').exists()).toBe(false)
  })
})

describe('the settings of an editor that the window gives or takes back', () => {
  const mountEditor = (disk: Disk, settings: EditorSettings | undefined) => {
    const given = ref<EditorSettings | undefined>(settings)
    const failures: unknown[] = []
    wrapper = mount(TextEditor, {
      props: {
        state: createTabState(PATH),
        deps: {
          files: disk.files,
          buffers: undefined,
          events: { onVaultChange: () => ({ dispose: () => undefined }) },
          settings: given,
        },
      },
      attachTo: document.body,
      global: { config: { errorHandler: (error: unknown) => failures.push(error) } },
    })
    return { given, failures }
  }

  it('reach the editor that is drawn when the text of the file is read after the change', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const answerRead = holdNextRead(disk)
    const { given, failures } = mountEditor(disk, { lineNumbers: false, softWrap: true })

    given.value = { lineNumbers: true, softWrap: false }
    await flushPromises()
    answerRead()
    await flushPromises()

    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(true)
    expect(wrapper!.find('.cm-content.cm-lineWrapping').exists()).toBe(false)
    expect(failures).toStrictEqual([])
  })

  it('leave the editor as it is when the window gives none', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { given, failures } = mountEditor(disk, { lineNumbers: true, softWrap: false })
    await flushPromises()

    given.value = undefined
    await flushPromises()

    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(true)
    expect(failures).toStrictEqual([])
  })
})

describe('typing in a text file', () => {
  it('writes the whole text over the fingerprint the file was read with', async () => {
    const disk = createDisk({ [PATH]: 'Milk\nBread\n' })
    const read = disk.getAt(PATH)
    const { editor } = await openEditor(disk)

    typeAtEnd(editor, 'Eggs\n')

    await vi.waitFor(() =>
      expect(disk.files.writeText).toHaveBeenLastCalledWith(PATH, 'Milk\nBread\nEggs\n', read),
    )
    expect(disk.getText(PATH)).toBe('Milk\nBread\nEggs\n')
  })

  it('writes the next edit over the fingerprint the write before answered', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor } = await openEditor(disk)
    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))
    const written = disk.getAt(PATH)

    typeAtEnd(editor, 'Eggs\n')

    await vi.waitFor(() =>
      expect(disk.files.writeText).toHaveBeenLastCalledWith(PATH, 'Milk\nBread\nEggs\n', written),
    )
    expect(disk.getText(PATH)).toBe('Milk\nBread\nEggs\n')
  })

  it('keeps one write in flight, and writes the edits typed during it in the next, with the newest text', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const write = disk.files.writeText.getMockImplementation()!
    let finish!: () => void
    disk.files.writeText.mockImplementationOnce(
      (path, text, baseline) =>
        new Promise((resolve) => {
          finish = () => resolve(write(path, text, baseline))
        }),
    )
    const { editor } = await openEditor(disk)

    typeAtEnd(editor, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    typeAtEnd(editor, 'c')
    typeAtEnd(editor, 'd')
    await flushPromises()
    expect(disk.files.writeText).toHaveBeenCalledTimes(1)
    finish()

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('abcd'))
    expect(disk.files.writeText).toHaveBeenCalledTimes(2)
    expect(disk.files.writeText.mock.calls[1]?.[1]).toBe('abcd')
  })

  it('writes a file of Windows line endings with Windows line endings', async () => {
    const disk = createDisk({ [PATH]: 'Milk\r\nBread\r\n' })
    const { editor } = await openEditor(disk)

    typeAtEnd(editor, 'Eggs\n')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\r\nBread\r\nEggs\r\n'))
  })

  it('shows that a write failed, and tries again on the next edit', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const read = disk.getAt(PATH)
    disk.files.writeText.mockResolvedValueOnce(asFailure<FileFailure>('readOnly'))
    const { editor } = await openEditor(disk)

    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))
    expect(disk.getText(PATH)).toBe('Milk\n')
    typeAtEnd(editor, 'Eggs\n')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\nEggs\n'))
    expect(disk.files.writeText).toHaveBeenLastCalledWith(PATH, 'Milk\nBread\nEggs\n', read)
  })
})

describe('a text file changed on disk while its tab has typed text', () => {
  const openStaleFile = async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const opened = await openEditor(disk)
    disk.change(PATH, 'Milk\nTea\n')
    typeAtEnd(opened.editor, 'Bread\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))
    return { disk, ...opened }
  }

  it('pauses saving, overwrites nothing, and offers to keep the typed text or take the disk version', async () => {
    const { disk, editor } = await openStaleFile()

    expect(getAlert().text()).toContain('changed on disk')
    expect(getButtons().map((one) => one.text())).toStrictEqual([
      'Keep my version',
      'Use disk version',
    ])
    expect(disk.getText(PATH)).toBe('Milk\nTea\n')
    expect(editor.state.doc.toString()).toBe('Milk\nBread\n')
  })

  it('writes the typed text over the disk version when the person keeps it', async () => {
    const { disk } = await openStaleFile()

    await getButtons()[0]!.trigger('click')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))
    await vi.waitFor(() => expect(getAlert().exists()).toBe(false))
  })

  it('shows the disk version and writes nothing when the person takes it', async () => {
    const { disk, editor } = await openStaleFile()
    const writes = disk.files.writeText.mock.calls.length

    await getButtons()[1]!.trigger('click')

    await vi.waitFor(() => expect(editor.state.doc.toString()).toBe('Milk\nTea\n'))
    expect(getAlert().exists()).toBe(false)
    expect(disk.getText(PATH)).toBe('Milk\nTea\n')
    expect(disk.files.writeText).toHaveBeenCalledTimes(writes)
  })

  it('writes later edits over the disk version it took', async () => {
    const { disk, editor } = await openStaleFile()
    await getButtons()[1]!.trigger('click')
    await vi.waitFor(() => expect(editor.state.doc.toString()).toBe('Milk\nTea\n'))

    typeAtEnd(editor, 'Eggs\n')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nTea\nEggs\n'))
  })
})

describe('a text file removed while its tab has typed text', () => {
  it('keeps the typed text, pauses saving, and writes the file again when the person recreates it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor } = await openEditor(disk)
    disk.remove(PATH)

    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))

    expect(getAlert().text()).toContain('removed')
    expect(getButtons().map((one) => one.text())).toStrictEqual(['Recreate it'])
    expect(editor.state.doc.toString()).toBe('Milk\nBread\n')
    expect(disk.getText(PATH)).toBeUndefined()

    await getButtons()[0]!.trigger('click')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))
    expect(disk.files.writeText).toHaveBeenLastCalledWith(PATH, 'Milk\nBread\n', null)
  })
})

describe('a text file removed while its tab has no typed text', () => {
  it('writes the file again with the text of the tab when the person recreates it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, host } = await openEditor(disk)
    disk.remove(PATH)

    host.events.emitVaultChange({ paths: [PATH] })
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))
    expect(getButtons().map((one) => one.text())).toStrictEqual(['Recreate it'])

    await getButtons()[0]!.trigger('click')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\n'))
    expect(disk.files.writeText).toHaveBeenLastCalledWith(PATH, 'Milk\n', null)
    expect(editor.state.doc.toString()).toBe('Milk\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(false))
  })
})

describe('a change of the vault naming the file of a tab', () => {
  it('leaves the tab as it is when the change is its own write', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, host } = await openEditor(disk)
    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))
    const writes = disk.files.writeText.mock.calls.length

    host.events.emitVaultChange({ paths: [PATH] })
    await flushPromises()

    expect(editor.state.doc.toString()).toBe('Milk\nBread\n')
    expect(getAlert().exists()).toBe(false)
    expect(disk.files.writeText).toHaveBeenCalledTimes(writes)
  })

  it('shows the new text of the file when the tab has no unsaved text', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, host } = await openEditor(disk)
    disk.change(PATH, 'Tea\n')

    host.events.emitVaultChange({ paths: [PATH] })

    await vi.waitFor(() => expect(editor.state.doc.toString()).toBe('Tea\n'))
    expect(disk.files.writeText).not.toHaveBeenCalled()
  })

  it('shows the newest text of the file when an older read of it answers last', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, host } = await openEditor(disk)
    const answerFirstRead = holdNextRead(disk)
    disk.change(PATH, 'Tea\n')
    host.events.emitVaultChange({ paths: [PATH] })
    disk.change(PATH, 'Coffee\n')
    host.events.emitVaultChange({ paths: [PATH] })
    await vi.waitFor(() => expect(editor.state.doc.toString()).toBe('Coffee\n'))

    answerFirstRead()
    await flushPromises()

    expect(editor.state.doc.toString()).toBe('Coffee\n')
    expect(getAlert().exists()).toBe(false)
  })

  it('keeps the typed text when a read started before its write answers after the write', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, host } = await openEditor(disk)
    const answerRead = holdNextRead(disk)
    host.events.emitVaultChange({ paths: [PATH] })
    await vi.waitFor(() => expect(disk.files.readText).toHaveBeenCalledTimes(2))
    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))

    answerRead()
    await flushPromises()

    expect(editor.state.doc.toString()).toBe('Milk\nBread\n')
    expect(getAlert().exists()).toBe(false)
  })

  it('leaves a tab of another file as it is', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n', 'lists/other.txt': 'Salt\n' })
    const { editor, host } = await openEditor(disk)
    disk.change('lists/other.txt', 'Pepper\n')

    host.events.emitVaultChange({ paths: ['lists/other.txt'] })
    await flushPromises()

    expect(editor.state.doc.toString()).toBe('Milk\n')
  })

  it('leaves the tab as it is when a change of the vault names no file', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, host } = await openEditor(disk)
    disk.change(PATH, 'Tea\n')

    host.events.emitVaultChange({})
    await flushPromises()

    expect(editor.state.doc.toString()).toBe('Milk\n')
    expect(disk.files.readText).toHaveBeenCalledTimes(1)
  })
})

describe('a text file when the window quits', () => {
  it('writes the text a tab has not written yet', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const write = disk.files.writeText.getMockImplementation()!
    let finish!: () => void
    disk.files.writeText.mockImplementationOnce(
      (path, text, baseline) =>
        new Promise((resolve) => {
          finish = () => resolve(write(path, text, baseline))
        }),
    )
    const { editor, buffers } = await openEditor(disk)
    typeAtEnd(editor, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    typeAtEnd(editor, 'c')

    const quitting = buffers.flush()
    finish()
    await quitting

    expect(disk.getText(PATH)).toBe('abc')
  })

  it('stops the quit on text that cannot be written, and writes it when the person keeps it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, buffers } = await openEditor(disk)
    disk.change(PATH, 'Milk\nTea\n')
    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))

    const failure = await buffers.flush().then(
      () => null,
      (error: unknown) => error,
    )

    if (!isUnsavedBuffersError(failure)) throw new Error(`the quit went on with ${String(failure)}`)
    expect(failure.unsaved.map((one) => one.name)).toStrictEqual([PATH])
    expect(disk.getText(PATH)).toBe('Milk\nTea\n')

    await failure.unsaved[0]!.keep()

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
  })
})

describe('a text file opened in a window that keeps no buffers', () => {
  it('shows the text of the file and saves what is typed into it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })

    const { editor, buffers } = await openEditor(disk, PATH, false)
    typeAtEnd(editor, 'Bread\n')

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('Milk\nBread\n'))
    expect(buffers.getTracked()).toStrictEqual([])
  })
})

describe('a text file whose tab closes', () => {
  const closeTab = () => {
    wrapper!.unmount()
    wrapper = null
  }

  it('writes the text the tab has not written yet, and lets the file go', async () => {
    const disk = createDisk({ [PATH]: 'a' })
    const write = disk.files.writeText.getMockImplementation()!
    let finish!: () => void
    disk.files.writeText.mockImplementationOnce(
      (path, text, baseline) =>
        new Promise((resolve) => {
          finish = () => resolve(write(path, text, baseline))
        }),
    )
    const { editor, buffers } = await openEditor(disk)
    typeAtEnd(editor, 'b')
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(1))
    typeAtEnd(editor, 'c')

    closeTab()
    finish()

    await vi.waitFor(() => expect(disk.getText(PATH)).toBe('abc'))
    await vi.waitFor(() => expect(buffers.getTracked()).toStrictEqual([]))
  })

  it('keeps the typed text it cannot write, so the quit stops on it and writes it when the person keeps it', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const { editor, buffers } = await openEditor(disk)
    disk.change(PATH, 'Milk\nTea\n')
    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))

    closeTab()
    const failure = await buffers.flush().then(
      () => null,
      (error: unknown) => error,
    )

    if (!isUnsavedBuffersError(failure)) throw new Error(`the quit went on with ${String(failure)}`)
    expect(failure.unsaved.map((one) => one.name)).toStrictEqual([PATH])
    expect(disk.getText(PATH)).toBe('Milk\nTea\n')

    await failure.unsaved[0]!.keep()

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
  })

  it('keeps the typed text a failed write left, and writes it when the window quits', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    disk.files.writeText.mockResolvedValueOnce(asFailure<FileFailure>('unreachable'))
    disk.files.writeText.mockResolvedValueOnce(asFailure<FileFailure>('unreachable'))
    const { editor, buffers } = await openEditor(disk)
    typeAtEnd(editor, 'Bread\n')
    await vi.waitFor(() => expect(getAlert().exists()).toBe(true))

    closeTab()
    await vi.waitFor(() => expect(disk.files.writeText).toHaveBeenCalledTimes(2))
    await buffers.flush()

    expect(disk.getText(PATH)).toBe('Milk\nBread\n')
  })
})

describe('a text file whose tab closes before its text is read', () => {
  it('creates no editor for the text that is read after the tab is closed', async () => {
    const disk = createDisk({ [PATH]: 'Milk\n' })
    const answerRead = holdNextRead(disk)
    const drawn = vi.spyOn(EditorView.prototype, 'requestMeasure')
    const { buffers } = await open(disk)

    wrapper!.unmount()
    wrapper = null
    answerRead()
    await flushPromises()

    expect(drawn).not.toHaveBeenCalled()
    expect(buffers.getTracked()).toStrictEqual([])
    drawn.mockRestore()
  })
})
