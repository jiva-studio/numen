import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { EditorView, WidgetType } from '@codemirror/view'
import { StateField, type Extension } from '@codemirror/state'
import { syntaxTree } from '@codemirror/language'
import type { MarkdownConfig } from '@lezer/markdown'
import type { EditorExtensionEntry, EditorExtensionHost } from '@numen/plugin-sdk'
import MarkdownNoteEditor from './MarkdownNoteEditor.vue'
import { createEditorSettingsContext } from '../testing/editorSettings'
import {
  createNoteEditorEnvironment,
  type NoteEditorEnvironment,
} from '../model/createNoteEditorEnvironment'
import { createPluginExtensions } from '../model/pluginExtensions'
import { RenderWidget } from '../editor/model/live/renderer'

const NOTE = 'first line\nsecond line\n\nelsewhere'

function createHost(initial: readonly EditorExtensionEntry[] = []) {
  let entries = initial
  const handlers = new Set<(entries: readonly EditorExtensionEntry[]) => void>()
  const fail = vi.fn()
  const reportConflict = vi.fn()
  const editorExtensions: EditorExtensionHost = {
    get: () => entries,
    onChange: (handler) => {
      handlers.add(handler)
      return { dispose: () => handlers.delete(handler) }
    },
    fail,
    reportConflict,
  }
  const environment = createNoteEditorEnvironment(
    createEditorSettingsContext({ lineNumbers: false, softWrap: true }).context.settings,
    editorExtensions,
  )
  return {
    environment,
    extensions: editorExtensions,
    fail,
    reportConflict,
    set(next: readonly EditorExtensionEntry[]) {
      entries = next
      for (const handler of handlers) handler(entries)
    },
  }
}

const entry = (id: string, extension: Extension): EditorExtensionEntry => ({
  pluginId: 'md.example',
  id,
  extension,
})

const mountEditor = (environment: NoteEditorEnvironment) =>
  mount(MarkdownNoteEditor, {
    props: { modelValue: NOTE, path: 'a.md', environment },
    attachTo: document.body,
  })

const mountNote = (environment: NoteEditorEnvironment, modelValue: string) => {
  const wrapper = mount(MarkdownNoteEditor, {
    props: { modelValue, path: 'a.md', environment },
    attachTo: document.body,
  })
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  return { wrapper, view }
}

const diagram = (id: string): EditorExtensionEntry => ({
  pluginId: 'md.example',
  id,
  renderers: [
    {
      node: 'FencedCode',
      language: 'diagram',
      display: 'block',
      render: (input, element) => {
        element.dataset.diagram = id
        element.textContent = id + input.text
      },
    },
  ],
})

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the extensions other plugins add to the editor', () => {
  it('uses the next matching renderer after disposal without reparsing', async () => {
    const body = 'intro\n\n```diagram\nA\n```'
    const first = diagram('one')
    const second = diagram('two')
    const host = createHost([first, second])
    const { view, wrapper } = mountNote(host.environment, body)
    expect(view.contentDOM.textContent).toContain('oneA')
    const tree = syntaxTree(view.state)
    host.set([second])
    await nextTick()
    expect(view.contentDOM.textContent).toContain('twoA')
    expect(syntaxTree(view.state)).toBe(tree)
    host.set([])
    await nextTick()
    expect(view.contentDOM.textContent).toContain('diagram')
    expect(view.state.doc.toString()).toBe(body)
    wrapper.unmount()
  })

  it('finishes editing a focused widget before disposal', async () => {
    const onBlur = vi.fn()
    class Field extends WidgetType {
      toDOM() {
        const field = document.createElement('input')
        field.addEventListener('blur', onBlur)
        return field
      }
    }
    const field: EditorExtensionEntry = {
      pluginId: 'md.example',
      id: 'field',
      widgets: [{ node: 'FencedCode', display: 'block', create: () => new Field() }],
    }
    const host = createHost([field])
    const { view, wrapper } = mountNote(host.environment, 'intro\n\n```diagram\nA\n```')
    view.contentDOM.querySelector('input')?.focus()
    host.set([field, diagram('one')])
    expect(onBlur).not.toHaveBeenCalled()
    host.set([])
    expect(onBlur).toHaveBeenCalledTimes(1)
    await nextTick()
    expect(view.contentDOM.querySelector('input')).toBeNull()
    wrapper.unmount()
  })

  it('opens the source when a person clicks a rendered block', () => {
    const host = createHost([diagram('one')])
    const { view, wrapper } = mountNote(host.environment, 'intro\n\n```diagram\nA\n```')
    const block = view.contentDOM.querySelector<HTMLElement>('[data-diagram]')
    expect(block?.textContent).toBe('oneA')
    block?.click()
    expect(view.contentDOM.textContent).toContain('diagram')
    wrapper.unmount()
  })

  it('draws the contents of a fenced block in a quote with blank lines and indentation', () => {
    const body = 'intro\n\n> ```Diagram title\n> A\n>\n>   B\n> ```'
    const host = createHost([diagram('one')])
    const { view, wrapper } = mountNote(host.environment, body)
    expect(view.contentDOM.querySelector('[data-diagram]')?.textContent).toBe('oneA\n\n  B')
    expect(view.state.doc.toString()).toBe(body)
    wrapper.unmount()
  })

  it('releases the rendered element once after CodeMirror reuses it for an equal widget', async () => {
    const { view, wrapper } = mountNote(createHost().environment, NOTE)
    const owner = diagram('one')
    const dispose = vi.fn()
    const renderer = {
      node: 'Image',
      display: 'inline' as const,
      render: () => ({ dispose }),
    }
    const input = {
      path: 'a.md',
      source: '![Lake](lake.png)',
      text: '![Lake](lake.png)',
      isReadOnly: false,
      language: '',
    }
    const first = new RenderWidget(owner, renderer, input)
    const next = new RenderWidget(owner, renderer, input)
    const element = first.toDOM(view)
    await flushPromises()
    expect(next.eq(first)).toBe(true)
    next.destroy(element)
    first.destroy(element)
    expect(dispose).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('cancels the old render when a new handler takes its place', async () => {
    const dispose = vi.fn()
    let complete: (() => void) | undefined
    let signal: AbortSignal | undefined
    const slow: EditorExtensionEntry = {
      pluginId: 'md.example',
      id: 'slow',
      renderers: [
        {
          node: 'FencedCode',
          display: 'block',
          render: (_input, element, abort) => {
            signal = abort
            return new Promise((resolve) => {
              complete = () => {
                element.textContent = 'late'
                resolve({ dispose })
              }
            })
          },
        },
      ],
    }
    const host = createHost([slow])
    const { view, wrapper } = mountNote(host.environment, 'intro\n\n```diagram\nA\n```')
    host.set([diagram('fast')])
    await nextTick()
    expect(signal?.aborted).toBe(true)
    complete?.()
    await flushPromises()
    expect(view.contentDOM.textContent).toContain('fastA')
    expect(view.contentDOM.textContent).not.toContain('late')
    wrapper.unmount()
    expect(dispose).toHaveBeenCalledTimes(1)
  })

  it('shows the source and error of one failed block and keeps the next one', async () => {
    const host = createHost([
      {
        pluginId: 'md.example',
        id: 'diagram',
        renderers: [
          {
            node: 'FencedCode',
            display: 'block',
            render: async (input, element) => {
              if (input.text === 'bad') throw new Error('Bad diagram')
              element.textContent = 'drawn'
            },
          },
        ],
      },
    ])
    const body = 'intro\n\n```diagram\nbad\n```\n\n```diagram\ngood\n```'
    const { view, wrapper } = mountNote(host.environment, body)
    await flushPromises()
    expect(view.contentDOM.textContent).toContain('```diagram\nbad\n```')
    expect(view.contentDOM.textContent).toContain('Bad diagram')
    expect(view.contentDOM.textContent).toContain('drawn')
    expect(host.fail).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('reserves an embedded note for its handler and leaves the image to the next one', async () => {
    const host = createHost([
      {
        pluginId: 'md.example',
        id: 'images',
        renderers: [
          {
            node: 'Image',
            display: 'inline',
            canRender: (input) => !input.source.startsWith('![['),
            render: (_input, element) => {
              element.textContent = 'image'
            },
          },
          {
            node: 'Image',
            display: 'block',
            canRender: (input) => input.source.startsWith('![['),
            render: (_input, element) => {
              element.textContent = 'embedded'
            },
          },
        ],
      },
    ])
    const { view, wrapper } = mountNote(host.environment, 'intro\n\n![[Note]]\n\n![a](p.png)')
    expect(view.contentDOM.textContent).toContain('embedded')
    expect(view.contentDOM.textContent).toContain('image')
    expect(view.contentDOM.querySelector('.cm-wikilink')).toBeNull()
    host.set([])
    await nextTick()
    expect(view.contentDOM.textContent).toContain('![[Note]]')
    expect(view.contentDOM.textContent).toContain('![a](p.png)')
    wrapper.unmount()
  })

  it('applies the next rule of the same name after disposal', async () => {
    const createSyntax = (node: string): MarkdownConfig => ({
      defineNodes: [node],
      parseInline: [
        {
          name: 'Dollar',
          before: 'Emphasis',
          parse: (context, next, pos) =>
            next === 36 ? context.addElement(context.elt(node, pos, pos + 1)) : -1,
        },
      ],
    })
    const first = { pluginId: 'md.one', id: 'one', syntax: createSyntax('One') }
    const second = { pluginId: 'md.two', id: 'two', syntax: createSyntax('Two') }
    const host = createHost([first, second])
    const { view, wrapper } = mountNote(host.environment, 'a $ b')
    expect(syntaxTree(view.state).toString()).toContain('One')
    view.dispatch({ changes: { from: 0, insert: 'x' }, selection: { anchor: 1 } })
    host.set([second])
    await nextTick()
    expect(syntaxTree(view.state).toString()).toContain('Two')
    expect(view.state.selection.main.head).toBe(1)
    expect(view.state.doc.toString()).toBe('xa $ b')
    wrapper.unmount()
  })

  it('reports a syntax collision under the second plugin and keeps the first rule', async () => {
    const syntax = { defineNodes: ['Example'] }
    const first = { pluginId: 'md.one', id: 'one', syntax }
    const second = { pluginId: 'md.two', id: 'two', syntax }
    const host = createHost([first, second])
    const { wrapper } = mountNote(host.environment, 'a note')
    await flushPromises()
    expect(host.reportConflict).toHaveBeenCalledExactlyOnceWith(second, expect.any(Error))
    expect(host.fail).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('leaves the grammar usable when a rule removes a base parser or refers to a missing one', async () => {
    const host = createHost([
      {
        pluginId: 'md.example',
        id: 'remove',
        syntax: { remove: ['Emphasis'] },
      },
      {
        pluginId: 'md.example',
        id: 'missing',
        syntax: { parseInline: [{ name: 'Dollar', before: 'Other', parse: () => -1 }] },
      },
    ])
    const { view, wrapper } = mountNote(host.environment, '*a*')
    expect(syntaxTree(view.state).toString()).toContain('Emphasis')
    await flushPromises()
    expect(host.fail).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('draws no widget while no plugin adds an extension', async () => {
    const host = createHost()
    const wrapper = mountEditor(host.environment)
    await flushPromises()

    expect(wrapper.find('[data-added]').exists()).toBe(false)
    expect(wrapper.text()).toContain('first line')
  })

  it('applies a registered extension and drops it when the plugin disposes it', async () => {
    const marker = EditorView.editorAttributes.of({ 'data-added': 'yes' })
    const host = createHost()
    const wrapper = mountEditor(host.environment)
    await flushPromises()
    expect(wrapper.find('[data-added]').exists()).toBe(false)

    host.set([entry('marker', marker)])
    await nextTick()
    await flushPromises()
    expect(wrapper.find('[data-added="yes"]').exists()).toBe(true)

    host.set([])
    await nextTick()
    await flushPromises()
    expect(wrapper.find('[data-added]').exists()).toBe(false)
  })

  it('switches off an extension that cannot be built and keeps the editor working', async () => {
    const broken = StateField.define({
      create() {
        throw new Error('broken')
      },
      update: (value) => value,
    })
    const host = createHost([entry('broken', broken)])
    const wrapper = mountEditor(host.environment)
    await flushPromises()

    expect(host.fail).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('first line')
  })

  it('reports a failing extension after the read that found it, not during it', async () => {
    const broken = StateField.define({
      create() {
        throw new Error('broken')
      },
      update: (value) => value,
    })
    const host = createHost([entry('broken', broken)])

    expect(createPluginExtensions(host.extensions).list.value).toHaveLength(0)
    expect(host.fail).not.toHaveBeenCalled()

    await Promise.resolve()
    expect(host.fail).toHaveBeenCalledTimes(1)
  })
})
