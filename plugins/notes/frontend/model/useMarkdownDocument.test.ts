import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, shallowReactive, type Ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { EditorState, type Extension } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { editorNotePath, type EditorHandle, type NoteTabState } from '@numen/plugin-sdk'
import {
  getEditorExtensions,
  getEditorLanguage,
  useMarkdownDocument,
  type DocumentEmit,
  type DocumentOptions,
} from './useMarkdownDocument'
import { pluginExtensionEntries } from './pluginExtensions'

type MutableDocumentOptions = { -readonly [K in keyof DocumentOptions]: DocumentOptions[K] }

const createNoteState = (overrides: Partial<NoteTabState> = {}): NoteTabState => ({
  path: 'state.md',
  body: ref(''),
  isLoading: ref(false),
  errorMessage: ref(''),
  updateBody: vi.fn(),
  save: vi.fn(),
  ...overrides,
})

function mountDocument(
  props: DocumentOptions,
  editorRef: Ref<EditorHandle | null> = ref(null),
  onBeforeMount?: () => void,
) {
  const emitted: unknown[][] = []
  const emit = ((event: string, value?: string) => {
    emitted.push(value === undefined ? [event] : [event, value])
  }) as DocumentEmit
  let doc!: ReturnType<typeof useMarkdownDocument>

  const Harness = defineComponent({
    setup() {
      doc = useMarkdownDocument(props, emit, editorRef)
      onBeforeMount?.()
      return () => h('div')
    },
  })

  const wrapper = mount(Harness)
  return { wrapper, doc, emitted }
}

afterEach(() => {
  pluginExtensionEntries.value = []
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('getEditorLanguage', () => {
  it('resolves language from filePath, path, or state path', () => {
    expect(getEditorLanguage({ filePath: 'notes/a.txt' })).toBe('plaintext')
    expect(getEditorLanguage({ path: 'notes/a.txt' })).toBe('plaintext')
    expect(getEditorLanguage({ filePath: 'config/a.json' })).toBe('json')
    expect(getEditorLanguage({ path: 'config/a.json' })).toBe('json')
    expect(getEditorLanguage({ state: createNoteState({ path: 'data.json' }) })).toBe('json')
    expect(
      getEditorLanguage({ filePath: 'a.json', state: createNoteState({ path: 'b.md' }) }),
    ).toBe('json')
    expect(getEditorLanguage({ filePath: 'notes/a.md' })).toBe('markdown')
    expect(getEditorLanguage({ path: '.txt.md' })).toBe('markdown')
    expect(getEditorLanguage({ path: '.json.md' })).toBe('markdown')
    expect(getEditorLanguage({})).toBe('markdown')
  })
})

describe('getEditorExtensions', () => {
  it('returns own extension directly when no plugin extensions are registered', () => {
    const custom: Extension = EditorView.editorAttributes.of({ 'data-own': '1' })
    expect(getEditorExtensions({})).toBeUndefined()
    expect(getEditorExtensions({ extensions: custom })).toBe(custom)
  })

  it('combines own extension, editorNotePath, and plugin extensions when registered', () => {
    const own: Extension = EditorView.editorAttributes.of({ 'data-own': '1' })
    const pluginExt: Extension = EditorView.editorAttributes.of({ 'data-plugin': '1' })
    pluginExtensionEntries.value = [{ pluginId: 'p', id: 'ext', extension: pluginExt }]

    const combined = getEditorExtensions({ filePath: 'notes/a.md', extensions: own })
    expect(Array.isArray(combined)).toBe(true)
    const combinedState = EditorState.create({ extensions: combined! })
    expect(combinedState.facet(editorNotePath)).toBe('notes/a.md')
    expect(combinedState.facet(EditorView.editorAttributes)).toStrictEqual([
      { 'data-own': '1' },
      { 'data-plugin': '1' },
    ])

    const withoutOwn = getEditorExtensions({})
    expect(withoutOwn).toBeDefined()
    const emptyPathState = EditorState.create({ extensions: withoutOwn! })
    expect(emptyPathState.facet(editorNotePath)).toBe('')
  })
})

describe('useMarkdownDocument', () => {
  it('parses frontmatter and tracks dirty state across edits and saves', () => {
    const state = createNoteState({ body: ref('---\ntitle: Demo\n---\nBody') })
    const { wrapper, doc, emitted } = mountDocument({ filePath: 'demo.md', state })

    expect(doc.frontmatter.value).toStrictEqual({
      data: { title: 'Demo' },
      content: 'Body',
    })
    expect(doc.isDirty.value).toBe(false)

    doc.onUpdateModelValue('---\ntitle: Demo\n---\nEdited')
    expect(doc.isDirty.value).toBe(true)
    expect(emitted).toStrictEqual([
      ['update:modelValue', '---\ntitle: Demo\n---\nEdited'],
      ['change', '---\ntitle: Demo\n---\nEdited'],
    ])
    expect(state.updateBody).toHaveBeenCalledWith('---\ntitle: Demo\n---\nEdited')

    doc.onSave()
    expect(doc.isDirty.value).toBe(false)
    expect(emitted.at(-1)).toStrictEqual(['save'])
    expect(state.save).toHaveBeenCalledTimes(1)

    wrapper.unmount()
  })

  it('handles update and save without host state', () => {
    const { wrapper, doc, emitted } = mountDocument({ modelValue: 'start', filePath: 'a.md' })

    doc.onUpdateModelValue('updated')
    expect(doc.isDirty.value).toBe(true)
    expect(emitted).toStrictEqual([
      ['update:modelValue', 'updated'],
      ['change', 'updated'],
    ])

    doc.onSave()
    expect(doc.isDirty.value).toBe(false)
    expect(emitted.at(-1)).toStrictEqual(['save'])

    wrapper.unmount()
  })

  it('trims whitespace-only error messages before falling back to state or frontmatter error', () => {
    const state = createNoteState({ errorMessage: ref('state failure') })
    const first = mountDocument({ errorMessage: '   ', state })
    expect(first.doc.displayErrorMessage.value).toBe('state failure')
    first.wrapper.unmount()

    const stateBlank = createNoteState({
      body: ref('---\ntitle: [broken\n---\nBody'),
      errorMessage: ref('   '),
    })
    const second = mountDocument({ state: stateBlank })
    expect(second.doc.displayErrorMessage.value).toBe('frontmatter unreadable')
    second.wrapper.unmount()
  })

  it('keeps local content when non-host modelValue clears or echoes current content', async () => {
    const props = shallowReactive<MutableDocumentOptions>({
      modelValue: 'initial',
      filePath: 'a.md',
    })
    const { wrapper, doc } = mountDocument(props)

    props.modelValue = ''
    await nextTick()
    expect(doc.docContent.value).toBe('initial')

    doc.onUpdateModelValue('typed')
    expect(doc.isDirty.value).toBe(true)

    props.modelValue = 'typed'
    await nextTick()
    expect(doc.isDirty.value).toBe(true)

    wrapper.unmount()
  })

  it('attaches editor immediately before mount and again when editorRef changes', async () => {
    const attachEditor = vi.fn()
    const handle1 = { focus: vi.fn(), measure: vi.fn(), reveal: vi.fn(() => true) }
    const handle2 = { focus: vi.fn(), measure: vi.fn(), reveal: vi.fn(() => true) }
    const editorRef = ref<EditorHandle | null>(handle1)
    let callsBeforeMount = 0

    const { wrapper } = mountDocument(
      { filePath: 'a.md', state: createNoteState({ attachEditor }) },
      editorRef,
      () => {
        callsBeforeMount = attachEditor.mock.calls.length
      },
    )

    expect(callsBeforeMount).toBe(1)
    expect(attachEditor).toHaveBeenCalledWith(handle1)

    editorRef.value = handle2
    await nextTick()
    expect(attachEditor).toHaveBeenLastCalledWith(handle2)

    wrapper.unmount()
  })

  it('does not fetch on mount when content already exists or path is empty', async () => {
    const fetched = vi.fn(() => Promise.resolve(new Response('from disk')))
    vi.stubGlobal('fetch', fetched)

    const withContent = mountDocument({ modelValue: 'present', filePath: 'a.md' })
    const withoutPath = mountDocument({})
    await flushPromises()

    expect(fetched).not.toHaveBeenCalled()
    withContent.wrapper.unmount()
    withoutPath.wrapper.unmount()
  })

  it('surfaces HTTP failures and network rejections when loading from path', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.resolve(new Response('', { status: 404 }))),
    )
    const notFound = mountDocument({ filePath: 'missing.md' })
    await flushPromises()
    expect(notFound.doc.displayErrorMessage.value).toBe('missing.md: 404')
    notFound.wrapper.unmount()

    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('network offline'))),
    )
    const rejected = mountDocument({ filePath: 'offline.md' })
    await flushPromises()
    expect(rejected.doc.displayErrorMessage.value).toBe('Numen is not responding; retrying')
    rejected.wrapper.unmount()
  })

  it('does not overwrite content typed while a path load is in flight', async () => {
    let finishFetch!: (res: Response) => void
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise<Response>((resolve) => {
            finishFetch = resolve
          }),
      ),
    )

    const { wrapper, doc } = mountDocument({ filePath: 'slow.md' })
    doc.onUpdateModelValue('typed first')
    finishFetch(new Response('from disk'))
    await flushPromises()

    expect(doc.docContent.value).toBe('typed first')
    wrapper.unmount()
  })

  it('resets and reloads when activePath changes, and skips reload when empty, prefilled, or host-owned', async () => {
    const fetched = vi.fn((url: string) => Promise.resolve(new Response(`loaded:${url}`)))
    vi.stubGlobal('fetch', fetched)

    const props = shallowReactive<MutableDocumentOptions>({ filePath: 'first.md', modelValue: '' })
    const { wrapper, doc } = mountDocument(props)
    await flushPromises()
    expect(fetched).toHaveBeenCalledTimes(1)
    expect(doc.docContent.value).toContain('first.md')

    doc.onUpdateModelValue('local edits')
    props.filePath = 'second.md'
    await flushPromises()
    expect(fetched).toHaveBeenCalledTimes(2)
    expect(doc.docContent.value).toContain('second.md')

    props.filePath = ''
    await flushPromises()
    expect(doc.docContent.value).toBe('')
    expect(fetched).toHaveBeenCalledTimes(2)

    props.modelValue = 'preset'
    props.filePath = 'third.md'
    await flushPromises()
    expect(doc.docContent.value).toBe('preset')
    expect(fetched).toHaveBeenCalledTimes(2)

    wrapper.unmount()

    const hostProps = shallowReactive<MutableDocumentOptions>({
      filePath: 'host-a.md',
      state: createNoteState({ body: ref('') }),
    })
    const hostMounted = mountDocument(hostProps)
    await flushPromises()
    hostProps.filePath = 'host-b.md'
    await flushPromises()
    expect(fetched).toHaveBeenCalledTimes(2)
    hostMounted.wrapper.unmount()
  })
})
