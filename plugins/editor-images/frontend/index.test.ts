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
  const file = new File(['png'], 'lake.png', { type: 'image/png' })
  Object.defineProperty(file, 'arrayBuffer', {
    value: () => Promise.resolve(new ArrayBuffer(3)),
  })
  const paste = () => {
    const event = new Event('paste', { bubbles: true, cancelable: true })
    Object.defineProperty(event, 'clipboardData', { value: { files: [file] } })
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
