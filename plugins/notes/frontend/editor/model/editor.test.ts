import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, reactive, ref, type Ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { syntaxTree, type LanguageSupport } from '@codemirror/language'
import { EditorView } from '@codemirror/view'
import { json } from '@codemirror/lang-json'
import { previewCompartment } from './setup'
import { useEditor, type EditorProps } from './editor'

const loadLanguageState = vi.hoisted(() => ({
  calls: [] as string[],
  override: null as ((name: string) => Promise<LanguageSupport | null>) | null,
}))

vi.mock('../lib/config/languages', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/config/languages')>()
  return {
    ...actual,
    loadLanguage: (name: string) => {
      loadLanguageState.calls.push(name)
      const fn = loadLanguageState.override
      loadLanguageState.override = null
      return fn ? fn(name) : actual.loadLanguage(name)
    },
  }
})

function mountUseEditor(
  props: EditorProps,
  options: {
    text?: Ref<string>
    host?: Ref<HTMLElement | null>
    attachTo?: Element
  } = {},
) {
  const text = options.text ?? ref('one\ntwo\nthree')
  const host = options.host ?? ref<HTMLElement | null>(null)
  const useProvidedHost = options.host !== undefined
  const emit = vi.fn()
  let handle!: ReturnType<typeof useEditor>

  const Harness = defineComponent({
    setup() {
      handle = useEditor({
        host,
        props,
        text,
        keysId: 'keys-id',
        emit,
      })
      return () => (useProvidedHost ? h('div') : h('div', { ref: host }))
    },
  })

  const wrapper = mount(Harness, { attachTo: options.attachTo ?? document.body })
  const view = host.value ? EditorView.findFromDOM(host.value) : null
  return { wrapper, handle, view, text, host, emit }
}

afterEach(() => {
  loadLanguageState.calls.length = 0
  loadLanguageState.override = null
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

describe('useEditor without a mounted host', () => {
  it('safely ignores lifecycle methods and prop changes when host is null', async () => {
    const props = reactive<EditorProps>({
      isLive: true,
      isReadonly: false,
      change: null,
      extensions: undefined,
      softWrap: true,
      lineNumbers: false,
      tabSize: 2,
    })
    const { wrapper, handle } = mountUseEditor(props, { host: ref<HTMLElement | null>(null) })

    expect(handle.focus()).toBe(false)
    expect(() => handle.measure()).not.toThrow()

    props.isLive = false
    props.isReadonly = true
    props.change = { id: 'c1', from: 0, to: 1, text: 'x' }
    props.extensions = EditorView.editorAttributes.of({ 'data-x': '1' })
    props.softWrap = false
    props.lineNumbers = true
    props.tabSize = 4
    await nextTick()

    expect(() => wrapper.unmount()).not.toThrow()
  })
})

describe('useEditor mounting, focus, reveal, and unmount', () => {
  it('mounts inside a ShadowRoot using the shadow root as the editor root', () => {
    const outer = document.createElement('div')
    document.body.appendChild(outer)
    const shadow = outer.attachShadow({ mode: 'open' })
    const inner = document.createElement('div')
    shadow.appendChild(inner)

    const { wrapper, view } = mountUseEditor({}, { host: ref<HTMLElement | null>(inner) })
    expect(view).not.toBeNull()
    expect(view!.root).toBe(shadow)
    wrapper.unmount()
  })

  it('does not dispatch a language reconfigure when no language is provided on mount', async () => {
    const dispatchSpy = vi.spyOn(EditorView.prototype, 'dispatch')
    const { wrapper } = mountUseEditor({})
    await flushPromises()
    expect(dispatchSpy).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('returns true from focus, scrolls reveal to start with focus, and destroys on unmount', () => {
    const destroySpy = vi.spyOn(EditorView.prototype, 'destroy')
    const scrollSpy = vi.spyOn(EditorView, 'scrollIntoView')
    const { wrapper, handle, view } = mountUseEditor({})
    expect(view).not.toBeNull()

    expect(handle.focus()).toBe(true)
    expect(document.activeElement).toBe(view!.contentDOM)

    const active = document.activeElement as HTMLElement | null
    active?.blur()
    expect(document.activeElement).not.toBe(view!.contentDOM)

    const expectedFrom = view!.state.doc.line(2).from
    expect(handle.reveal(1)).toBe(true)
    expect(scrollSpy).toHaveBeenCalledWith(expectedFrom, { y: 'start' })
    expect(document.activeElement).toBe(view!.contentDOM)

    wrapper.unmount()
    expect(destroySpy).toHaveBeenCalledTimes(1)
    expect(handle.focus()).toBe(false)
  })
})

describe('useEditor reactive reconfiguration', () => {
  it('reconfigures isLive, extensions, softWrap, and lineNumbers including undefined defaults', async () => {
    const props = reactive<EditorProps>({
      isLive: true,
      extensions: EditorView.editorAttributes.of({ 'data-ext': 'yes' }),
      softWrap: false,
      lineNumbers: true,
    })
    const { wrapper, view } = mountUseEditor(props)
    expect(view).not.toBeNull()

    expect(previewCompartment.get(view!.state)).toHaveLength(3)
    expect(view!.dom.getAttribute('data-ext')).toBe('yes')
    expect(view!.contentDOM.classList.contains('cm-lineWrapping')).toBe(false)
    expect(view!.dom.querySelector('.cm-lineNumbers')).not.toBeNull()

    props.isLive = false
    props.extensions = undefined
    props.softWrap = undefined
    props.lineNumbers = undefined
    await nextTick()

    expect(previewCompartment.get(view!.state)).toHaveLength(1)
    expect(view!.dom.getAttribute('data-ext')).toBeNull()
    expect(view!.contentDOM.classList.contains('cm-lineWrapping')).toBe(true)
    expect(view!.dom.querySelector('.cm-lineNumbers')).toBeNull()

    props.isLive = undefined
    await nextTick()
    expect(previewCompartment.get(view!.state)).toHaveLength(3)

    wrapper.unmount()
  })

  it('reconfigures language on change, falls back to prose on load failure, and ignores stale loads', async () => {
    const props = reactive<EditorProps>({ language: undefined, isLive: false })
    const { wrapper, view } = mountUseEditor(props, { text: ref('{ "a": 1 }') })
    expect(view).not.toBeNull()
    expect(syntaxTree(view!.state).topNode.name).toBe('Document')

    props.language = 'json'
    await vi.waitFor(() => {
      expect(syntaxTree(view!.state).topNode.name).toBe('JsonText')
    })

    loadLanguageState.calls.length = 0
    props.language = undefined
    await flushPromises()
    expect(loadLanguageState.calls).toStrictEqual([])
    expect(syntaxTree(view!.state).topNode.name).toBe('Document')

    props.language = 'json'
    await vi.waitFor(() => {
      expect(syntaxTree(view!.state).topNode.name).toBe('JsonText')
    })

    loadLanguageState.override = () => Promise.reject(new Error('load failed'))
    props.language = 'broken'
    await flushPromises()
    expect(syntaxTree(view!.state).topNode.name).toBe('Document')

    let resolveStale!: (support: LanguageSupport | null) => void
    loadLanguageState.override = () =>
      new Promise((resolve) => {
        resolveStale = resolve
      })
    props.language = 'json'
    await nextTick()
    props.language = undefined
    await nextTick()
    resolveStale(json())
    await flushPromises()
    expect(syntaxTree(view!.state).topNode.name).toBe('Document')

    wrapper.unmount()
  })

  it('ignores a language load that resolves after unmount', async () => {
    let resolveAfterUnmount!: (support: LanguageSupport | null) => void
    loadLanguageState.override = () =>
      new Promise((resolve) => {
        resolveAfterUnmount = resolve
      })
    const props = reactive<EditorProps>({ language: 'json', isLive: false })
    const { wrapper } = mountUseEditor(props, { text: ref('{ "a": 1 }') })
    wrapper.unmount()

    expect(() => resolveAfterUnmount(json())).not.toThrow()
    await flushPromises()
  })
})
