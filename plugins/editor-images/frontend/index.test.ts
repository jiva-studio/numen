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
])(
  'inserts the chosen file at the phone caret in %s only while editing',
  async (doc, anchor, expected) => {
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
    const pick = vi.spyOn(HTMLInputElement.prototype, 'click').mockImplementation(function (
      this: HTMLInputElement,
    ) {
      const file = new File(['png'], 'lake.png', { type: 'image/png' })
      Object.defineProperty(file, 'arrayBuffer', {
        value: () => Promise.resolve(new ArrayBuffer(3)),
      })
      Object.defineProperty(this, 'files', { value: [file] })
      this.dispatchEvent(new Event('change'))
    })
    onTestFinished(() => {
      pick.mockRestore()
      view.destroy()
    })
    expect(view.dom.querySelector('.cm-image-insert')).toBeNull()
    view.dispatch({ effects: mode.reconfigure(EditorState.readOnly.of(false)) })
    const button = view.dom.querySelector<HTMLButtonElement>('.cm-image-insert')
    expect(button?.getAttribute('aria-label')).toBe('Insert image')
    button?.click()
    await vi.waitFor(() => expect(view.state.doc.toString()).toBe(expected))
    expect(createBytes).toHaveBeenCalledWith('Survey/lake.png', new Uint8Array(3))
    view.dispatch({ effects: mode.reconfigure(EditorState.readOnly.of(true)) })
    expect(view.dom.querySelector('.cm-image-insert')).toBeNull()
  },
)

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
