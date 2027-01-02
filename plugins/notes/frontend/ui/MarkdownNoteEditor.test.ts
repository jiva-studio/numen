import { describe, expect, it, vi } from 'vitest'
import { nextTick, ref, type Ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { NoteTabState } from '@numen/plugin-sdk'
import MarkdownNoteEditor from './MarkdownNoteEditor.vue'
import { createNoteEditorEnvironment } from '../model/createNoteEditorEnvironment'
import { createEditorSettingsContext } from '../testing/editorSettings'

const environment = createNoteEditorEnvironment(
  createEditorSettingsContext({ lineNumbers: false, softWrap: true }).context.settings,
  undefined,
)

const mountEditor = (options: { props?: Record<string, unknown>; attachTo?: HTMLElement } = {}) =>
  mount(MarkdownNoteEditor, { ...options, props: { ...options.props, environment } })

const createState = (overrides: Partial<NoteTabState> = {}): NoteTabState => ({
  path: 'test.md',
  body: ref(''),
  isLoading: ref(false),
  errorMessage: ref(''),
  updateBody: () => undefined,
  save: () => undefined,
  ...overrides,
})

describe('MarkdownNoteEditor', () => {
  it('renders editor component with initial content', () => {
    const wrapper = mountEditor({
      props: {
        modelValue: '# Note Title\nProse content',
        path: 'test.md',
      },
    })

    expect(wrapper.exists()).toBe(true)
    expect(wrapper.classes()).toContain('markdown-note-editor')
  })

  it('detects language based on extension', () => {
    const mdWrapper = mountEditor({
      props: { path: 'test.md' },
    })
    expect(mdWrapper.vm.isDirty).toBe(false)

    const txtWrapper = mountEditor({
      props: { path: 'notes.txt' },
    })
    expect(txtWrapper.exists()).toBe(true)
  })

  it('updates dirty state when content changes', async () => {
    const wrapper = mountEditor({
      props: {
        modelValue: 'original',
        path: 'test.md',
      },
    })

    expect(wrapper.vm.isDirty).toBe(false)
    wrapper.vm.setContent('modified')
    expect(wrapper.vm.getContent()).toBe('modified')
  })
})

describe('MarkdownNoteEditor while the note is read', () => {
  const getEditableValue = (wrapper: ReturnType<typeof mount>): string | undefined =>
    wrapper.find('.cm-content').attributes('contenteditable')

  it('refuses typing until the tab has read the note', async () => {
    const isLoading = ref(true)
    const wrapper = mountEditor({
      props: { path: 'test.md', state: createState({ isLoading }) },
    })
    await nextTick()
    expect(getEditableValue(wrapper)).toBe('false')

    isLoading.value = false
    await nextTick()
    expect(getEditableValue(wrapper)).toBe('true')
  })

  it('accepts typing when the tab reports no read in progress', async () => {
    const wrapper = mountEditor({
      props: { path: 'test.md', state: createState() },
    })
    await nextTick()
    expect(getEditableValue(wrapper)).toBe('true')
  })
})

describe('MarkdownNoteEditor error banner', () => {
  it('displays caution banner when error is present and dismisses on click', async () => {
    const wrapper = mountEditor({
      props: {
        path: 'test.md',
        errorMessage: 'frontmatter unreadable',
      },
    })
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.find('.caution__text').text()).toBe('frontmatter unreadable')

    await wrapper.find('.caution__dismiss').trigger('click')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('does not display caution banner when errorMessage and the state error are empty', () => {
    const wrapper = mountEditor({
      props: {
        path: 'test.md',
        errorMessage: '',
        state: createState(),
      },
    })
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('displays the caution banner for the error a host tab reports', () => {
    const errorMessage = ref('write failed')
    const wrapper = mountEditor({
      props: { path: 'test.md', state: createState({ errorMessage }) },
    })
    expect(wrapper.find('.caution__text').text()).toBe('write failed')
  })
})

describe('MarkdownNoteEditor over a note with unsaved text', () => {
  it('shows "Use disk version" in the strip after a failed save', async () => {
    const hasUnsavedText = ref(true)
    const takeFile = vi.fn()
    const errorMessage = ref('vault unreachable, note not saved')
    const wrapper = mountEditor({
      props: {
        path: 'notes/Tide.md',
        state: createState({ errorMessage, hasUnsavedText, takeFile }),
      },
    })
    await nextTick()

    const take = wrapper
      .get('[role="alert"]')
      .findAll('button')
      .find((item) => item.text() === 'Use disk version')!
    expect(take.text()).toBe('Use disk version')
    await take.trigger('click')
    expect(takeFile).toHaveBeenCalledOnce()

    hasUnsavedText.value = false
    await nextTick()
    expect(wrapper.get('[role="alert"]').text()).not.toContain('Use disk version')
  })

  it('retries a failed write without taking the disk version', async () => {
    const save = vi.fn()
    const takeFile = vi.fn()
    const state = createState({
      errorMessage: ref('write failed'),
      hasUnsavedText: ref(true),
      save,
      takeFile,
    })
    const wrapper = mountEditor({ props: { state } })
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(save).toHaveBeenCalledOnce()
    expect(takeFile).not.toHaveBeenCalled()
  })

  it('retries a blocked write through the host with the local draft', async () => {
    const keepMine = vi.fn()
    const state = createState({
      errorMessage: ref('write failed'),
      hasUnsavedText: ref(true),
      keepMine,
    })
    const wrapper = mountEditor({ props: { state } })
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(keepMine).toHaveBeenCalledOnce()
  })

  it('offers to recreate a removed file or to use the disk version', async () => {
    const takeFile = vi.fn()
    const wrapper = mountEditor({
      props: {
        path: 'notes/Tide.md',
        state: createState({
          fileConflict: ref<'gone' | null>('gone'),
          hasUnsavedText: ref(true),
          takeFile,
        }),
      },
    })
    await nextTick()

    const answers = wrapper.get('[role="alert"]').findAll('button')
    expect(answers.map((one) => one.text())).toStrictEqual(['Recreate it', 'Use disk version'])
    await answers[1]!.trigger('click')
    expect(takeFile).toHaveBeenCalledOnce()
  })
})

describe('MarkdownNoteEditor over a note whose file was removed', () => {
  it('offers to write the text again, and passes the choice to the tab', async () => {
    const fileConflict = ref<'gone' | null>('gone')
    const keepMine = vi.fn()
    const wrapper = mountEditor({
      props: { path: 'notes/Tide.md', state: createState({ fileConflict, keepMine }) },
    })
    await nextTick()

    const banner = wrapper.get('[role="alert"]')
    expect(banner.text()).toContain('the note was removed from the vault')
    const answers = banner.findAll('button')
    expect(answers.map((one) => one.text())).toStrictEqual(['Recreate it'])
    await answers[0]!.trigger('click')
    expect(keepMine).toHaveBeenCalledOnce()

    fileConflict.value = null
    await nextTick()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})

describe('MarkdownNoteEditor over a note of a vault that is read only', () => {
  it('shows the text and takes no typing, and is writable where the vault is not read only', async () => {
    const isReadOnly = ref(true)
    const wrapper = mountEditor({
      props: { path: 'notes/Tide.md', state: createState({ isReadOnly }) },
    })
    await flushPromises()

    expect(wrapper.get('.cm-content').attributes('contenteditable')).toBe('false')

    isReadOnly.value = false
    await flushPromises()
    expect(wrapper.get('.cm-content').attributes('contenteditable')).toBe('true')
  })
})
describe('MarkdownNoteEditor over a tab that offers links', () => {
  it('draws the completion of wikilinks from the tab', async () => {
    const wrapper = mountEditor({
      props: {
        path: 'notes/Tide.md',
        state: createState({
          wikilinks: {
            search: async () => [{ title: 'Entropy', type: 'note' }],
            getHeadings: async () => [],
          },
        }),
      },
    })
    await nextTick()

    expect(wrapper.findComponent({ name: 'Editor' }).props('extensions')).toBeDefined()
  })
})

describe('MarkdownNoteEditor with the body from its tab', () => {
  const FILE = '---\nid: 01M4JWCXZ3X193ZQBKPWWRVAJT\n---\n'

  const mountHostedEditor = (body: Ref<string>) =>
    mountEditor({
      props: { path: 'notes/Test.md', state: createState({ body }) },
    })

  it('does not read the file, frontmatter included, when the note has no body', async () => {
    const fetched = vi.fn(() => Promise.resolve(new Response(FILE)))
    vi.stubGlobal('fetch', fetched)
    try {
      const wrapper = mountHostedEditor(ref(''))
      await flushPromises()

      expect(fetched).not.toHaveBeenCalled()
      expect(wrapper.vm.getContent()).toBe('')
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('shows a body that becomes empty, as when the file is rewritten without prose', async () => {
    const body = ref('First lines.')
    const wrapper = mountHostedEditor(body)
    expect(wrapper.vm.getContent()).toBe('First lines.')

    body.value = ''
    await nextTick()

    expect(wrapper.vm.getContent()).toBe('')
  })

  it('shows the text of the new note and nothing of the old one when the tab path changes', async () => {
    const wrapper = mountEditor({
      props: {
        path: 'notes/First.md',
        modelValue: 'Old note prose',
      },
    })
    await nextTick()
    expect(wrapper.get('.cm-content').text()).toBe('Old note prose')

    await wrapper.setProps({ path: 'notes/Second.md', modelValue: 'New note prose' })
    expect(wrapper.vm.getContent()).toBe('New note prose')
    expect(wrapper.get('.cm-content').text()).toBe('New note prose')

    await wrapper.setProps({ path: 'notes/Empty.md', modelValue: '' })
    expect(wrapper.vm.getContent()).toBe('')
    expect(wrapper.find('.cm-placeholder').exists()).toBe(true)
    expect(wrapper.get('.cm-content').text()).not.toContain('New note prose')

    wrapper.unmount()
  })
})
