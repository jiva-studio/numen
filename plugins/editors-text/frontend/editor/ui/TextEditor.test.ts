/**
 * A text file in a Text Editor tab: the plugin as the window activates it, with its real tab and editor. The
 * window is a stand-in that records what the tab asks of it and answers the state a test sets.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { ref, type Component } from 'vue'
import { EditorView } from '@codemirror/view'
import type { EditorSettings, OpenBuffer, ReaderTabState, VaultFiles } from '@numen/plugin-sdk'
import {
  createMockBufferHost,
  createMockHostServices,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate } from '../../index'
import TextEditor from './TextEditor.vue'
import { createDisk } from '../../testing/disk'
import { createRecordedBuffers } from '../../testing/recordedBuffers'

const PATH = 'lists/todo.txt'

const createTabState = (attachBuffer?: ReaderTabState['attachBuffer']): ReaderTabState => ({
  path: PATH,
  title: 'todo.txt',
  selector: null,
  ranges: null,
  savePlace: () => undefined,
  reportPlace: () => undefined,
  ...(attachBuffer ? { attachBuffer } : {}),
})

let wrapper: VueWrapper | null = null

const closeTab = () => {
  wrapper?.unmount()
  wrapper = null
}

afterEach(closeTab)

const openTab = (state = createTabState(), hasBuffers = true) => {
  const disk = createDisk({ [PATH]: 'Milk\n' })
  const context = createMockPluginContext({
    initialEditorSettings: { lineNumbers: false, softWrap: true },
  })
  const recorded = createRecordedBuffers()
  activate(
    context,
    createMockHostServices({
      files: disk.files as unknown as VaultFiles,
      ...(hasBuffers ? { buffers: { ...createMockBufferHost(), open: recorded.open } } : {}),
    }),
  )
  const reader = context.getRegisteredReaders().find((one) => one.id === 'text')
  if (!reader) throw new Error('the plugin registered no text reader')
  wrapper = mount(reader.component as Component, { props: { state }, attachTo: document.body })
  return { disk, context, recorded }
}

const findEditor = (): EditorView | null => {
  const element = wrapper!.element.querySelector<HTMLElement>('.cm-editor')
  return element ? EditorView.findFromDOM(element) : null
}

const getEditor = (): EditorView => {
  const editor = findEditor()
  if (!editor) throw new Error('no editor drawn')
  return editor
}

/** The window read the file and shows its text. */
const showText = (recorded: ReturnType<typeof createRecordedBuffers>, text: string) => {
  recorded.setState({ status: 'clean' })
  recorded.getEditor().replaceText(text)
}

const openText = (text = 'Milk\n') => {
  const opened = openTab()
  showText(opened.recorded, text)
  return { ...opened, editor: getEditor() }
}

const typeAtEnd = (editor: EditorView, text: string) =>
  editor.dispatch({ changes: { from: editor.state.doc.length, insert: text } })

const getAlert = () => wrapper!.find('[role="alert"]')

const getButtons = () => getAlert().findAll('button')

const pressButton = (name: string) =>
  getButtons()
    .find((one) => one.text() === name)!
    .trigger('click')

describe('a text file opened in the Text Editor', () => {
  it('is opened by the window at the path of the tab, and read through the vault', async () => {
    const { disk, recorded } = openTab()

    expect(recorded.calls).toStrictEqual([`open ${PATH}`])
    expect(await recorded.getEditor().read(PATH)).toMatchObject({
      ok: true,
      value: { text: 'Milk\n' },
    })
    expect(disk.files.readText).toHaveBeenCalledWith(PATH)
  })

  it('takes no typing until the window read it', async () => {
    openTab()
    await flushPromises()

    expect(findEditor()).toBeNull()
    expect(getAlert().exists()).toBe(false)
  })

  it('shows the text the window read, which is no edit', () => {
    const { editor, recorded } = openText('Milk\nBread\n')

    expect(editor.state.doc.toString()).toBe('Milk\nBread\n')
    expect(recorded.calls).toStrictEqual([`open ${PATH}`])
  })

  it('takes typing where the file is empty, for which the window shows no text', async () => {
    const { recorded } = openTab()

    recorded.setState({ status: 'clean' })
    await flushPromises()
    typeAtEnd(getEditor(), 'Milk')

    expect(recorded.getEditor().getText()).toBe('Milk')
  })

  it.each([
    ['notText', 'This file is not a text file.'],
    ['tooLarge', 'This file is too large for the editor.'],
    ['missing', 'The file is not in the vault.'],
  ])('shows why it is not opened for the error %s, and takes no typing', async (error, words) => {
    const { recorded } = openTab()

    recorded.setState({ status: 'stuck', error })
    await flushPromises()

    expect(getAlert().text()).toBe(words)
    expect(findEditor()).toBeNull()
  })
})

describe('a text file opened in a window that keeps no open files', () => {
  it('is not read, and shows that it is not saved', async () => {
    const { disk } = openTab(createTabState(), false)
    await flushPromises()

    expect(getAlert().text()).toBe('Numen is not responding; the text was not saved.')
    expect(getButtons()).toHaveLength(0)
    expect(findEditor()).toBeNull()
    expect(disk.files.readText).not.toHaveBeenCalled()
  })
})

describe('typing in a text file', () => {
  it('tells the window of each edit, which then asks for the whole text', () => {
    const { editor, recorded } = openText()

    typeAtEnd(editor, 'Bread\n')
    typeAtEnd(editor, 'Eggs\n')

    expect(recorded.calls).toStrictEqual([`open ${PATH}`, 'recordEdit', 'recordEdit'])
    expect(recorded.getEditor().getText()).toBe('Milk\nBread\nEggs\n')
  })
})

describe('a text file changed on disk', () => {
  it('is shown in place of the text on screen, which is no edit', () => {
    const { editor, recorded } = openText()

    recorded.getEditor().replaceText('Tea\n')

    expect(editor.state.doc.toString()).toBe('Tea\n')
    expect(recorded.calls).toStrictEqual([`open ${PATH}`])
  })

  it('is not shown while a word is composed, nor until its last characters are written', async () => {
    const { editor, recorded } = openText()
    const { canReplaceText } = recorded.getEditor()
    expect(canReplaceText()).toBe(true)

    editor.contentDOM.dispatchEvent(new CompositionEvent('compositionstart'))
    expect(canReplaceText()).toBe(false)

    editor.contentDOM.dispatchEvent(new CompositionEvent('compositionend'))
    expect(canReplaceText()).toBe(false)
    await vi.waitFor(() => expect(canReplaceText()).toBe(true))
  })
})

describe('the settings of the editor changed while a text file is open', () => {
  it('show the line numbers and stop wrapping long lines when the person asks for that', async () => {
    const { context } = openText()
    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(false)
    expect(wrapper!.find('.cm-content.cm-lineWrapping').exists()).toBe(true)

    context.setEditorSettings({ lineNumbers: true, softWrap: false })
    await flushPromises()

    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(true)
    expect(wrapper!.find('.cm-content.cm-lineWrapping').exists()).toBe(false)
  })
})

describe('the settings of an editor that the window gives or takes back', () => {
  const mountEditor = (settings: EditorSettings | undefined) => {
    const given = ref<EditorSettings | undefined>(settings)
    const failures: unknown[] = []
    const recorded = createRecordedBuffers()
    wrapper = mount(TextEditor, {
      props: {
        state: createTabState(),
        deps: { files: createDisk({}).files, buffers: recorded, settings: given },
      },
      attachTo: document.body,
      global: { config: { errorHandler: (error: unknown) => failures.push(error) } },
    })
    return { given, failures, recorded }
  }

  it('reach the editor that is drawn when the text of the file is read after the change', async () => {
    const { given, failures, recorded } = mountEditor({ lineNumbers: false, softWrap: true })

    given.value = { lineNumbers: true, softWrap: false }
    await flushPromises()
    showText(recorded, 'Milk\n')

    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(true)
    expect(wrapper!.find('.cm-content.cm-lineWrapping').exists()).toBe(false)
    expect(failures).toStrictEqual([])
  })

  it('leave the editor as it is when the window gives none', async () => {
    const { given, failures, recorded } = mountEditor({ lineNumbers: true, softWrap: false })
    showText(recorded, 'Milk\n')

    given.value = undefined
    await flushPromises()

    expect(wrapper!.find('.cm-lineNumbers').exists()).toBe(true)
    expect(failures).toStrictEqual([])
  })
})

describe('a text file that was removed', () => {
  it('offers to make it again or to give the unsaved text up', async () => {
    const { recorded } = openText()
    recorded.setState({ status: 'gone', hasUnsavedText: true })
    await flushPromises()

    expect(getAlert().text()).toContain('the file was removed from the vault')
    expect(getButtons().map((one) => one.text())).toStrictEqual(['Recreate it', 'Use disk version'])

    recorded.calls.length = 0
    await pressButton('Recreate it')
    await pressButton('Use disk version')
    expect(recorded.calls).toStrictEqual(['keep', 'take'])
  })

  it('offers only to make it again where no text is unsaved', async () => {
    const { recorded } = openText()
    recorded.setState({ status: 'gone' })
    await flushPromises()

    expect(getButtons().map((one) => one.text())).toStrictEqual(['Recreate it'])
  })
})

describe('a text file whose save failed', () => {
  it('shows why, and offers the version on disk in place of the unsaved text', async () => {
    const { recorded } = openText()
    recorded.setState({ status: 'stuck', error: 'readOnly', hasUnsavedText: true })
    await flushPromises()

    expect(getAlert().text()).toContain('This vault is read only; the text was not saved.')
    expect(getButtons().map((one) => one.text())).toStrictEqual(['Use disk version'])

    recorded.calls.length = 0
    await pressButton('Use disk version')
    expect(recorded.calls).toStrictEqual(['take'])
  })

  it('shows no strip once it is saved', async () => {
    const { recorded } = openText()
    recorded.setState({ status: 'stuck', error: 'readOnly', hasUnsavedText: true })
    await flushPromises()

    recorded.setState({ status: 'clean', error: null, hasUnsavedText: false })
    await flushPromises()

    expect(getAlert().exists()).toBe(false)
  })
})

describe('a text file whose tab closes', () => {
  it('is attached to its tab, and closed by the window when the editor goes away', () => {
    const attached: (OpenBuffer | null)[] = []
    const { recorded } = openTab(createTabState((buffer) => attached.push(buffer)))
    expect(attached).toStrictEqual([recorded.buffer])

    closeTab()

    expect(attached).toStrictEqual([recorded.buffer, null])
    expect(recorded.calls).toStrictEqual([`open ${PATH}`, 'close'])
  })

  it('keeps its text without the editor, for a write that is made after the close', () => {
    const { editor, recorded } = openText()
    typeAtEnd(editor, 'Bread\n')

    closeTab()

    expect(recorded.getEditor().getText()).toBe('Milk\nBread\n')
    expect(recorded.getEditor().canReplaceText()).toBe(true)
    recorded.getEditor().replaceText('Milk\n')
    expect(recorded.getEditor().getText()).toBe('Milk\n')
  })

  it('draws no editor for a text that is read after the close', () => {
    const { recorded } = openTab()

    closeTab()
    showText(recorded, 'Milk\n')

    expect(document.querySelector('.cm-editor')).toBeNull()
    expect(recorded.getEditor().getText()).toBe('Milk\n')
  })
})
