import { Compartment, EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { asValue, editorNotePath, type VaultAttachments } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { expect, it, onTestFinished, vi } from 'vitest'
import { activate } from './index'

Range.prototype.getClientRects = () => Object.assign([], { item: () => null })
Range.prototype.getBoundingClientRect = () => new DOMRect()

const files: VaultAttachments = {
  list: async () => [],
  readBytes: async () => asValue(new Uint8Array()),
  createBytes: vi.fn(),
}

function createEditor(createBytes: VaultAttachments['createBytes']) {
  const plugin = createMockPluginContext({ target: 'desktop.notes' })
  const host = createMockHostServices({ attachments: { ...files, createBytes } })
  activate(plugin, host)
  const path = new Compartment()
  const view = new EditorView({
    parent: document.body,
    extensions: [
      path.of(editorNotePath.of('Survey/Day.md')),
      plugin.getRegisteredEditorExtensions()[0]?.extension ?? [],
    ],
  })
  onTestFinished(() => view.destroy())
  return { view, host, path }
}

function createImage(name: string) {
  const file = new File(['png'], name, { type: 'image/png' })
  Object.defineProperty(file, 'arrayBuffer', {
    value: () => Promise.resolve(new ArrayBuffer(3)),
  })
  return file
}

function createTransfer(images: File[]) {
  return {
    types: ['Files'],
    items: images.map((file) => ({ kind: 'file', type: file.type, getAsFile: () => file })),
    files: images,
    getData: () => '',
    dropEffect: 'none',
  }
}

it.each([
  ['Lake', 4, 'Lake![lake.png](lake.png)'],
  ['# Lake', 0, '![lake.png](lake.png)\n# Lake'],
])('pastes an image at the phone caret in %s only while editing', async (doc, anchor, expected) => {
  const plugin = createMockPluginContext({ target: 'mobile.notes' })
  const createBytes = vi.fn((path: string) => Promise.resolve(asValue(path)))
  activate(plugin, createMockHostServices({ attachments: { ...files, createBytes } }))
  const mode = new Compartment()
  const view = new EditorView({
    parent: document.body,
    doc,
    selection: { anchor },
    extensions: [
      editorNotePath.of('Survey/Day.md'),
      mode.of(EditorState.readOnly.of(true)),
      plugin.getRegisteredEditorExtensions()[0]?.extension ?? [],
    ],
  })
  const file = createImage('lake.png')
  const paste = () => {
    const event = new Event('paste', { bubbles: true, cancelable: true })
    Object.defineProperty(event, 'clipboardData', { value: createTransfer([file]) })
    view.contentDOM.dispatchEvent(event)
  }
  onTestFinished(() => view.destroy())
  paste()
  expect(createBytes).not.toHaveBeenCalled()
  view.dispatch({ effects: mode.reconfigure(EditorState.readOnly.of(false)) })
  paste()
  await vi.waitFor(() => expect(view.state.doc.toString()).toBe(expected))
  expect(createBytes).toHaveBeenCalledWith('Survey/lake.png', new Uint8Array(3))
})

it('links only the files imported for the current desktop editor', () => {
  const createBytes = vi.fn()
  const { view, path } = createEditor(createBytes)
  const target = view.dom.getAttribute('data-file-drop-id')
  expect(target).toBeTruthy()
  expect(view.dom.getAttribute('data-file-drop-target')).toBe('Survey')
  vi.spyOn(view, 'posAtCoords').mockReturnValue(0)
  const drop = () =>
    view.dom.dispatchEvent(
      new CustomEvent('numen:files-dropped', {
        detail: { target, x: 10, y: 12, paths: ['Survey/lake view.png', 'Other/file.png'] },
      }),
    )
  drop()
  expect(view.state.doc.toString()).toBe('![lake view.png](lake%20view.png)')
  view.dispatch({ effects: path.reconfigure(editorNotePath.of('Other/Day.md')) })
  drop()
  expect(view.state.doc.toString()).toBe('![lake view.png](lake%20view.png)')
  expect(createBytes).not.toHaveBeenCalled()
})

it('links the imported image when the note moves during the drop', () => {
  const { view, path, host } = createEditor(vi.fn())
  const target = view.dom.getAttribute('data-file-drop-id')
  vi.spyOn(view, 'posAtCoords').mockReturnValue(0)
  host.events.emitVaultChange({ renamed: [{ from: 'Survey/Day.md', to: 'Other/New.md' }] })
  view.dispatch({ effects: path.reconfigure(editorNotePath.of('Other/New.md')) })
  view.dom.dispatchEvent(
    new CustomEvent('numen:files-dropped', {
      detail: { target, x: 10, y: 12, paths: ['Survey/lake view.png'] },
    }),
  )
  expect(view.state.doc.toString()).toBe('![lake view.png](/Survey/lake%20view.png)')
})

it('accepts a file drop in the editor before the desktop window handles it', async () => {
  const createBytes = vi.fn((path: string) => Promise.resolve(asValue(path)))
  const { view } = createEditor(createBytes)
  const transfer = createTransfer([createImage('lake.png')])
  const onWindowDrag = vi.fn()
  document.documentElement.addEventListener('dragover', onWindowDrag)
  onTestFinished(() => document.documentElement.removeEventListener('dragover', onWindowDrag))
  const drag = new MouseEvent('dragover', { bubbles: true, cancelable: true })
  Object.defineProperty(drag, 'dataTransfer', { value: transfer })
  view.contentDOM.dispatchEvent(drag)
  expect(drag.defaultPrevented).toBe(true)
  expect(transfer.dropEffect).toBe('copy')
  expect(onWindowDrag).not.toHaveBeenCalled()
  const drop = new MouseEvent('drop', { bubbles: true, cancelable: true })
  Object.defineProperty(drop, 'dataTransfer', { value: transfer })
  vi.spyOn(view, 'posAtCoords').mockReturnValue(0)
  view.contentDOM.dispatchEvent(drop)
  await vi.waitFor(() => expect(view.state.doc.toString()).toBe('![lake.png](lake.png)'))
  expect(createBytes).toHaveBeenCalledTimes(1)
})

it('links the saved images even when another file in the same paste fails', async () => {
  const createBytes = vi.fn<VaultAttachments['createBytes']>(async (path) => asValue(path))
  createBytes.mockResolvedValueOnce(asValue('Survey/first.png'))
  createBytes.mockRejectedValueOnce(new Error('write failed'))
  const { view, host } = createEditor(createBytes)
  const show = vi.spyOn(host.ui.notices, 'show')
  const event = new Event('paste', { bubbles: true, cancelable: true })
  const images = ['first.png', 'second.png', 'third.png'].map(createImage)
  Object.defineProperty(event, 'clipboardData', { value: createTransfer(images) })
  view.contentDOM.dispatchEvent(event)
  await vi.waitFor(() =>
    expect(view.state.doc.toString()).toBe('![first.png](first.png)\n![third.png](third.png)'),
  )
  expect(show).toHaveBeenCalledExactlyOnceWith(expect.any(String), 'error')
})

it('keeps drawing available when the plugin only has read access', () => {
  const plugin = createMockPluginContext()
  const host = createMockHostServices({ attachments: files })
  activate({ ...plugin, identity: { ...plugin.identity, hasPermission: () => false } }, host)
  const [registration] = plugin.getRegisteredEditorExtensions()
  expect(registration?.extension).toBeUndefined()
  expect(registration?.renderers?.[0]?.node).toBe('Image')
  expect(plugin.getRegisteredCommands()).toEqual([])
})

it('draws an external image without reading a vault file', async () => {
  const plugin = createMockPluginContext()
  const host = createMockHostServices()
  activate(plugin, host)
  const renderer = plugin.getRegisteredEditorExtensions()[0]?.renderers?.[0]
  const element = document.createElement('span')
  const source = '![Lake|320](https://example.org/lake.png)'
  await renderer?.render(
    {
      source,
      path: 'Survey.md',
      isReadOnly: true,
      text: source,
      language: '',
    },
    element,
    new AbortController().signal,
  )
  const image = element.querySelector('img')
  expect(image?.src).toBe('https://example.org/lake.png')
  expect(image?.referrerPolicy).toBe('no-referrer')
  expect(image?.alt).toBe('Lake')
  expect(image?.width).toBe(320)
})

it.each(['../../Images/lake.png', '/Images/lake.png', '<../../Images/lake.png>'])(
  'reads an image elsewhere in the vault from %s',
  async (address) => {
    const plugin = createMockPluginContext()
    const readBytes = vi.fn(files.readBytes)
    activate(plugin, createMockHostServices({ attachments: { ...files, readBytes } }))
    const renderer = plugin.getRegisteredEditorExtensions()[0]?.renderers?.[0]
    const element = document.createElement('span')
    const source = `![Lake](${address})`
    const controller = new AbortController()
    const attachment = await renderer?.render(
      { source, text: source, path: 'Notes/Travel/Survey.md', language: '', isReadOnly: true },
      element,
      controller.signal,
    )
    controller.abort()
    attachment?.dispose()
    expect(readBytes).toHaveBeenCalledWith('Images/lake.png')
  },
)
