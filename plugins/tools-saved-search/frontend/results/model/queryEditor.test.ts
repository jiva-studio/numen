import { defineComponent, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { startCompletion } from '@codemirror/autocomplete'
import { diagnosticCount } from '@codemirror/lint'
import { Transaction } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { WORDS } from '../../words'
import { FUNCTIONS } from '../fixtures/responses'
import type { QueryFunction, QueryProblem } from '../lib/queryLanguage'
import QueryEditor from '../ui/QueryEditor.vue'
import { useQueryEditor, type QueryEditor as QueryEditorHandle } from './queryEditor'
import { QUERY_PAUSE_MS } from './queryPause'

let wrapper: VueWrapper | null = null

afterEach(() => {
  vi.useRealTimers()
  wrapper?.unmount()
  wrapper = null
})

interface OpenOptions {
  readonly problems?: readonly QueryProblem[]
  readonly functions?: readonly QueryFunction[]
  readonly onSave?: (payload: { query: string }) => void
}

const open = (query: string, options: OpenOptions = {}) => {
  wrapper = mount(QueryEditor, {
    attachTo: document.body,
    props: {
      id: 'query',
      query,
      problems: options.problems ?? [],
      functions: options.functions ?? [],
      ...(options.onSave ? { onSave: options.onSave } : {}),
    },
  })
  const dom = wrapper.element.querySelector('.cm-editor')
  const view = dom ? EditorView.findFromDOM(dom as HTMLElement) : null
  if (!view) throw new Error('the editor drew no view')
  return view
}

const mountEditor = (initialQuery: string, withHost = true) => {
  const captured: { handle: QueryEditorHandle | null } = { handle: null }
  const query = ref(initialQuery)
  const problems = ref<readonly QueryProblem[]>([])
  const onChange = vi.fn()
  const Harness = defineComponent({
    setup() {
      const host = ref<HTMLElement | null>(null)
      captured.handle = useQueryEditor({
        host,
        getQuery: () => query.value,
        getProblems: () => problems.value,
        getFunctions: () => FUNCTIONS.functions,
        onChange,
      })
      return { host }
    },
    template: withHost ? '<div ref="host" />' : '<div />',
  })
  wrapper = mount(Harness, { attachTo: document.body })
  const dom = wrapper.element.querySelector('.cm-editor')
  const view = dom ? EditorView.findFromDOM(dom as HTMLElement) : null
  if (!captured.handle) throw new Error('the composable returned no handle')
  return { handle: captured.handle, view, query, problems, onChange }
}

describe('the query of the editor', () => {
  it('follows a query changed outside', async () => {
    const view = open('words("gale")')

    await wrapper?.setProps({ query: 'words("calm")' })

    expect(view.state.doc.toString()).toBe('words("calm")')
  })

  it('keeps the text being typed', async () => {
    const view = open('words("gale")')
    view.dispatch({ changes: { from: 0, insert: ' ' }, userEvent: 'input.type' })

    await wrapper?.setProps({ query: 'words("calm")' })

    expect(view.state.doc.toString()).toBe(' words("gale")')
  })
})

describe('the caret of the query editor', () => {
  it('is drawn by the editor, in step with the text', () => {
    const view = open('words("gale")')

    expect(view.dom.querySelector('.cm-cursorLayer')).not.toBeNull()
  })

  it('stays at the insertion point as the characters before it are deleted', () => {
    const view = open('words("gale")')
    view.dispatch({ selection: { anchor: 11 } })

    for (let step = 0; step < 3; step += 1) {
      const head = view.state.selection.main.head
      view.dispatch({ changes: { from: head - 1, to: head }, userEvent: 'delete.backward' })
    }

    expect(view.state.doc.toString()).toBe('words("g")')
    expect(view.state.selection.main.head).toBe(8)
  })

  it('focuses the editor on mount and labels the field for assistive tools', () => {
    const view = open('words("gale")')

    expect(document.activeElement).toBe(view.contentDOM)
    expect(view.contentDOM.getAttribute('aria-label')).toBe(WORDS.queryField)
  })
})

describe('saving edits after typing pauses', () => {
  it('debounces edits and resets the pause timer on further typing', () => {
    vi.useFakeTimers()
    const view = open('words("gale")')

    view.dispatch({ changes: { from: 0, insert: ' ' }, userEvent: 'input.type' })
    vi.advanceTimersByTime(QUERY_PAUSE_MS - 1)
    expect(wrapper?.emitted('save')).toBeUndefined()

    view.dispatch({ changes: { from: 0, insert: ' ' }, userEvent: 'input.type' })
    vi.advanceTimersByTime(QUERY_PAUSE_MS / 2)
    expect(wrapper?.emitted('save')).toBeUndefined()

    vi.advanceTimersByTime(QUERY_PAUSE_MS / 2)
    expect(wrapper?.emitted('save')).toStrictEqual([[{ query: '  words("gale")' }]])
  })

  it('flushes a pending edit once on unmount and destroys the view', () => {
    vi.useFakeTimers()
    const onSave = vi.fn()
    const view = open('words("gale")', { onSave })
    const destroySpy = vi.spyOn(view, 'destroy')
    const mounted = wrapper!

    view.dispatch({
      changes: { from: 0, to: view.state.doc.length, insert: 'words("calm")' },
      userEvent: 'input.type',
    })
    mounted.unmount()
    wrapper = null
    vi.advanceTimersByTime(QUERY_PAUSE_MS * 2)

    expect(onSave).toHaveBeenCalledTimes(1)
    expect(onSave).toHaveBeenCalledWith({ query: 'words("calm")' })
    expect(destroySpy).toHaveBeenCalledTimes(1)
  })

  it('emits nothing on unmount when no edit is pending', () => {
    vi.useFakeTimers()
    const onSave = vi.fn()
    open('words("gale")', { onSave })
    const mounted = wrapper!

    mounted.unmount()
    wrapper = null

    expect(onSave).not.toHaveBeenCalled()
  })

  it('does not dispatch when external query matches current doc and clamps caret when shorter', async () => {
    vi.useFakeTimers()
    const view = open('words("gale")')
    view.dispatch({
      changes: { from: 0, to: view.state.doc.length, insert: 'words("calm")' },
      selection: { anchor: 13 },
    })
    vi.advanceTimersByTime(QUERY_PAUSE_MS)

    const dispatchSpy = vi.spyOn(view, 'dispatch')
    await wrapper?.setProps({ query: 'words("calm")' })
    expect(dispatchSpy).not.toHaveBeenCalled()

    await wrapper?.setProps({ query: 'path' })
    expect(view.state.doc.toString()).toBe('path')
    expect(view.state.selection.main.anchor).toBe(4)
  })
})

describe('indentation, formatting, diagnostics, navigation, and completion', () => {
  it('inserts an indent unit on Tab with an empty selection and indents lines when text is selected', () => {
    const view = open('words("gale")')
    const dispatchSpy = vi.spyOn(view, 'dispatch')

    const tabEmpty = new KeyboardEvent('keydown', {
      key: 'Tab',
      code: 'Tab',
      keyCode: 9,
      bubbles: true,
      cancelable: true,
    })
    view.contentDOM.dispatchEvent(tabEmpty)

    expect(tabEmpty.defaultPrevented).toBe(true)
    expect(view.state.doc.toString()).toBe('  words("gale")')
    const tr = dispatchSpy.mock.calls[0]?.[0]
    expect(tr).toBeInstanceOf(Transaction)
    if (tr instanceof Transaction) {
      expect(tr.scrollIntoView).toBe(true)
      expect(tr.isUserEvent('input')).toBe(true)
    }

    view.dispatch({ selection: { anchor: 2, head: 7 } })
    const tabSelected = new KeyboardEvent('keydown', {
      key: 'Tab',
      code: 'Tab',
      keyCode: 9,
      bubbles: true,
      cancelable: true,
    })
    view.contentDOM.dispatchEvent(tabSelected)

    expect(view.state.doc.toString()).toBe('    words("gale")')
    expect(view.state.selection.main.from).toBe(4)
    expect(view.state.selection.main.to).toBe(9)
  })

  it('formats the query via the button and shortcut, and skips dispatch when already formatted', async () => {
    const view = open('words( "gale" )&&hasTag("pier")')
    view.contentDOM.blur()
    const dispatchSpy = vi.spyOn(view, 'dispatch')

    await wrapper?.find('.saved-search__query-format').trigger('click')

    expect(view.state.doc.toString()).toBe('words("gale") && hasTag("pier")')
    expect(document.activeElement).toBe(view.contentDOM)
    const tr = dispatchSpy.mock.calls[0]?.[0]
    expect(tr).toBeInstanceOf(Transaction)
    if (tr instanceof Transaction) {
      expect(tr.scrollIntoView).toBe(true)
      expect(tr.isUserEvent('input.format')).toBe(true)
    }

    dispatchSpy.mockClear()
    await wrapper?.find('.saved-search__query-format').trigger('click')
    expect(dispatchSpy).not.toHaveBeenCalled()

    view.dispatch({
      changes: { from: 0, to: view.state.doc.length, insert: 'words( "storm" )' },
    })
    const shortcut = new KeyboardEvent('keydown', {
      key: 'F',
      code: 'KeyF',
      keyCode: 70,
      shiftKey: true,
      altKey: true,
      bubbles: true,
      cancelable: true,
    })
    view.contentDOM.dispatchEvent(shortcut)

    expect(shortcut.defaultPrevented).toBe(true)
    expect(view.state.doc.toString()).toBe('words("storm")')
  })

  it('shows diagnostics on mount and updates them when problems change', async () => {
    const view = open('meanin("gale")', {
      problems: [{ line: 1, column: 1, message: 'unknown function' }],
    })

    expect(diagnosticCount(view.state)).toBe(1)

    await wrapper?.setProps({ problems: [] })
    expect(diagnosticCount(view.state)).toBe(0)

    await wrapper?.setProps({
      problems: [{ line: 1, column: 1, message: 'still unknown' }],
    })
    expect(diagnosticCount(view.state)).toBe(1)
  })

  it('moves the caret to a clamped line and column and focuses the editor', () => {
    const { handle, view } = mountEditor('words("a")\nhasTag("b")')
    if (!view) throw new Error('the editor drew no view')
    view.contentDOM.blur()
    const dispatchSpy = vi.spyOn(view, 'dispatch')

    handle.moveTo(2, 4)
    expect(view.state.selection.main.anchor).toBe(14)
    expect(document.activeElement).toBe(view.contentDOM)
    expect(dispatchSpy).toHaveBeenCalledWith({
      selection: { anchor: 14 },
      scrollIntoView: true,
    })

    handle.moveTo(0, 0)
    expect(view.state.selection.main.anchor).toBe(0)

    handle.moveTo(99, 99)
    expect(view.state.selection.main.anchor).toBe(22)
  })

  it('is safe to mount and call handle methods without a host element', async () => {
    const { handle, view, problems } = mountEditor('words("a")', false)

    expect(view).toBeNull()
    expect(() => handle.focus()).not.toThrow()
    expect(() => handle.moveTo(1, 1)).not.toThrow()
    expect(() => handle.format()).not.toThrow()
    problems.value = [{ line: 1, column: 1, message: 'ignored' }]
    await Promise.resolve()
  })

  it('renders catalog completions in document.body without icons and with row details', async () => {
    const view = open('wo', { functions: FUNCTIONS.functions })
    view.dispatch({ selection: { anchor: 2 } })
    startCompletion(view)

    const tooltip = await vi.waitFor(() => {
      const found = document.body.querySelector<HTMLElement>('.cm-tooltip-autocomplete')
      if (!found || found.querySelectorAll('li').length === 0) {
        throw new Error('the completion list is not open')
      }
      return found
    })

    expect(document.body.contains(tooltip)).toBe(true)
    expect(view.dom.contains(tooltip)).toBe(false)
    expect(tooltip.querySelector('.cm-completionIcon')).toBeNull()
    expect(tooltip.querySelector('.cm-completionLabel')?.textContent).toBe('words')
    expect(tooltip.querySelector('.numen-query-option')?.textContent).toContain(
      'Finds passages that contain every word of the text.',
    )
  })
})
