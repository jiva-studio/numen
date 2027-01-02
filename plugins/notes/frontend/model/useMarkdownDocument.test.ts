import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, shallowReactive, type Ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { EditorState, type Extension } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { editorNotePath, type EditorHandle, type NoteTabState } from '@numen/plugin-sdk'
import {
  getEditorExtensions,
  useMarkdownDocument,
  type DocumentEmit,
  type DocumentOptions,
} from './useMarkdownDocument'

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
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('getEditorExtensions', () => {
  it('returns own extension directly when no plugin extensions are registered', () => {
    const custom: Extension = EditorView.editorAttributes.of({ 'data-own': '1' })
    expect(getEditorExtensions({}, [])).toBeUndefined()
    expect(getEditorExtensions({ extensions: custom }, [])).toBe(custom)
  })

  it('combines own extension, editorNotePath, and plugin extensions when registered', () => {
    const own: Extension = EditorView.editorAttributes.of({ 'data-own': '1' })
    const pluginExt: Extension = EditorView.editorAttributes.of({ 'data-plugin': '1' })
    const combined = getEditorExtensions({ path: 'notes/a.md', extensions: own }, [pluginExt])
    expect(Array.isArray(combined)).toBe(true)
    const combinedState = EditorState.create({ extensions: combined! })
    expect(combinedState.facet(editorNotePath)).toBe('notes/a.md')
    expect(combinedState.facet(EditorView.editorAttributes)).toStrictEqual([
      { 'data-own': '1' },
      { 'data-plugin': '1' },
    ])

    const withoutOwn = getEditorExtensions({}, [pluginExt])
    expect(withoutOwn).toBeDefined()
    const emptyPathState = EditorState.create({ extensions: withoutOwn! })
    expect(emptyPathState.facet(editorNotePath)).toBe('')
  })
})

describe('useMarkdownDocument', () => {
  it('tracks dirty state across edits and saves', () => {
    const state = createNoteState({ body: ref('---\ntitle: Demo\n---\nBody') })
    const { wrapper, doc, emitted } = mountDocument({ path: 'demo.md', state })

    expect(doc.isDirty.value).toBe(false)

    doc.onUpdateModelValue('---\ntitle: Demo\n---\nEdited')
    expect(doc.isDirty.value).toBe(true)
    expect(emitted).toStrictEqual([
      ['update:modelValue', '---\ntitle: Demo\n---\nEdited'],
      ['change', '---\ntitle: Demo\n---\nEdited'],
    ])
    expect(state.updateBody).toHaveBeenCalledWith(
      '---\ntitle: Demo\n---\nEdited',
      '---\ntitle: Demo\n---\nBody',
    )

    doc.onSave()
    expect(doc.isDirty.value).toBe(false)
    expect(emitted.at(-1)).toStrictEqual(['save'])
    expect(state.save).toHaveBeenCalledTimes(1)

    wrapper.unmount()
  })

  it('handles update and save without host state', () => {
    const { wrapper, doc, emitted } = mountDocument({ modelValue: 'start', path: 'a.md' })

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

  it('keeps a rejected edit visible and prevents saving a different body', async () => {
    const body = ref('Original')
    const state = createNoteState({ body, updateBody: () => false })
    const { wrapper, doc } = mountDocument({ state })
    body.value = 'Other editor'
    doc.onUpdateModelValue('My draft')
    await nextTick()
    expect(doc.docContent.value).toBe('My draft')
    expect(doc.displayErrorMessage.value).toContain('not been saved')
    doc.onSave()
    expect(state.save).not.toHaveBeenCalled()
    doc.rejected.restoreBody()
    expect(doc.docContent.value).toBe('Other editor')
    expect(doc.displayErrorMessage.value).toBe('')
    wrapper.unmount()
  })

  it('trims whitespace-only error messages before falling back to the error of the state', () => {
    const state = createNoteState({ errorMessage: ref('state failure') })
    const first = mountDocument({ errorMessage: '   ', state })
    expect(first.doc.displayErrorMessage.value).toBe('state failure')
    first.wrapper.unmount()

    const stateBlank = createNoteState({ errorMessage: ref('   ') })
    const second = mountDocument({ state: stateBlank })
    expect(second.doc.displayErrorMessage.value).toBe('')
    second.wrapper.unmount()
  })

  it('keeps local content when non-host modelValue clears or echoes current content', async () => {
    const props = shallowReactive<MutableDocumentOptions>({
      modelValue: 'initial',
      path: 'a.md',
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
    const handle1 = { focus: vi.fn(), measure: vi.fn(), reveal: vi.fn(async () => undefined) }
    const handle2 = { focus: vi.fn(), measure: vi.fn(), reveal: vi.fn(async () => undefined) }
    const editorRef = ref<EditorHandle | null>(handle1)
    let callsBeforeMount = 0

    const { wrapper } = mountDocument(
      { path: 'a.md', state: createNoteState({ attachEditor }) },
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

    const withContent = mountDocument({ modelValue: 'present', path: 'a.md' })
    const withoutPath = mountDocument({})
    await flushPromises()

    expect(fetched).not.toHaveBeenCalled()
    withContent.wrapper.unmount()
    withoutPath.wrapper.unmount()
  })

  it('resets content and dirty state when path changes to another note or an empty note', async () => {
    const props = shallowReactive<MutableDocumentOptions>({
      path: 'a.md',
      modelValue: 'Old note text',
    })
    const { wrapper, doc } = mountDocument(props)

    doc.onUpdateModelValue('Old note unsaved edit')
    expect(doc.docContent.value).toBe('Old note unsaved edit')
    expect(doc.isDirty.value).toBe(true)

    props.path = 'b.md'
    props.modelValue = 'New note text'
    await nextTick()
    expect(doc.docContent.value).toBe('New note text')
    expect(doc.isDirty.value).toBe(false)

    doc.onUpdateModelValue('New note unsaved edit')
    expect(doc.isDirty.value).toBe(true)

    props.path = 'empty.md'
    props.modelValue = ''
    await nextTick()
    expect(doc.docContent.value).toBe('')
    expect(doc.isDirty.value).toBe(false)

    wrapper.unmount()
  })

  it('clears dirty state when path changes to a note whose text matches the unsaved edits', async () => {
    const props = shallowReactive<MutableDocumentOptions>({
      path: 'a.md',
      modelValue: 'Original',
    })
    const { wrapper, doc } = mountDocument(props)

    doc.onUpdateModelValue('Shared text')
    expect(doc.isDirty.value).toBe(true)

    props.path = 'b.md'
    props.modelValue = 'Shared text'
    await nextTick()
    expect(doc.docContent.value).toBe('Shared text')
    expect(doc.isDirty.value).toBe(false)

    wrapper.unmount()
  })

  it('resets content and dirty state when host state switches to a different note path', async () => {
    const props = shallowReactive<MutableDocumentOptions>({
      state: createNoteState({ path: 'a.md', body: ref('First host note') }),
    })
    const { wrapper, doc } = mountDocument(props)

    doc.onUpdateModelValue('First host note edited')
    expect(doc.isDirty.value).toBe(true)

    props.state = createNoteState({ path: 'b.md', body: ref('Second host note') })
    await nextTick()
    expect(doc.docContent.value).toBe('Second host note')
    expect(doc.isDirty.value).toBe(false)

    doc.onUpdateModelValue('Second host note edited')
    expect(doc.isDirty.value).toBe(true)

    props.state = createNoteState({ path: 'empty.md', body: ref('') })
    await nextTick()
    expect(doc.docContent.value).toBe('')
    expect(doc.isDirty.value).toBe(false)

    wrapper.unmount()
  })
})
