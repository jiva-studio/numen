/**
 * The editor on a phone: a touch in a text that is only read, and the caret when the keyboard leaves less of the
 * editor in sight.
 */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EditorView } from '@codemirror/view'
import Editor from './Editor.vue'

const mounted: { unmount: () => void }[] = []

const mountEditor = (modelValue: string, isReadonly: boolean) => {
  const wrapper = mount(Editor, { attachTo: document.body, props: { modelValue, isReadonly } })
  mounted.push(wrapper)
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  return { wrapper, view }
}

const touch = (view: EditorView, pos: number) => {
  vi.spyOn(view, 'posAtCoords').mockImplementation(() => pos)
  const event = Object.assign(new Event('touchstart', { bubbles: true, cancelable: true }), {
    touches: [{ clientX: 40, clientY: 20 }],
    targetTouches: [{ clientX: 40, clientY: 20 }],
  })
  view.contentDOM.dispatchEvent(event)
}

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

describe('a touch', () => {
  it('puts the selection at its place in a text that is only read', () => {
    const { view } = mountEditor('milk and bread', true)

    touch(view, 6)

    expect(view.state.selection.main.head).toBe(6)
  })

  it('leaves the words that are selected in a text that is only read', () => {
    const { view } = mountEditor('milk and bread', true)
    view.dispatch({ selection: { anchor: 0, head: 4 } })

    touch(view, 6)

    expect(view.state.selection.main).toMatchObject({ from: 0, to: 4 })
  })

  it('leaves the caret in a text that is edited', () => {
    const { view } = mountEditor('milk and bread', false)

    touch(view, 6)

    expect(view.state.selection.main.head).toBe(0)
  })
})

describe('the caret, when the editor gets shorter', () => {
  const resizeEditor = (room: string, hasFocus = true) => {
    const observers: (() => void)[] = []
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe = vi.fn()
        disconnect = vi.fn()
        constructor(run: () => void) {
          observers.push(run)
        }
      },
    )
    const onResize = (): void => {
      for (const run of observers) run()
    }
    let height = 700
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(() => height)
    const { view } = mountEditor('milk\nbread', false)
    view.scrollDOM.style.scrollPaddingBottom = room
    if (hasFocus) view.focus()
    const scrollIntoView = vi.spyOn(EditorView, 'scrollIntoView')
    onResize()
    scrollIntoView.mockClear()
    height = 400
    onResize()
    return scrollIntoView
  }

  it('is scrolled into sight where the embedder draws over the editor', () => {
    expect(resizeEditor('100px')).toHaveBeenCalledTimes(1)
  })

  it('keeps its place without the focus', () => {
    expect(resizeEditor('100px', false)).not.toHaveBeenCalled()
  })

  it('keeps its place when nothing is drawn over the editor', () => {
    expect(resizeEditor('')).not.toHaveBeenCalled()
  })
})

describe('coming into view', () => {
  const showEditor = (isMeasuredInView: boolean) => {
    const observers: ((entries: readonly unknown[]) => void)[] = []
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        observe = vi.fn()
        disconnect = vi.fn()
        constructor(run: (entries: readonly unknown[]) => void) {
          observers.push(run)
        }
      },
    )
    const { view } = mountEditor('milk and bread', true)
    vi.spyOn(view, 'inView', 'get').mockReturnValue(isMeasuredInView)
    const requestMeasure = vi.spyOn(view, 'requestMeasure')
    for (const run of observers) run([])
    return requestMeasure
  }

  it('measures an editor that was measured out of view', () => {
    expect(showEditor(false)).toHaveBeenCalled()
  })

  it('does not measure an editor that was measured in view', () => {
    expect(showEditor(true)).not.toHaveBeenCalled()
  })
})

describe('a tap on a link in a text that is only read', () => {
  const tapLink = (view: EditorView) => {
    const link = view.dom.querySelector('.cm-wikilink')
    if (!link) throw new Error('the editor drew no link')
    touch(view, 6)
    for (const type of ['mousedown', 'click'])
      link.dispatchEvent(
        new MouseEvent(type, { bubbles: true, cancelable: true, clientX: 40, clientY: 20 }),
      )
  }

  it('clears the words that are selected, and opens the link when none are', () => {
    const { wrapper, view } = mountEditor('see [[Tide]] now', true)
    view.dispatch({ selection: { anchor: 0, head: 3 } })

    tapLink(view)

    expect(view.state.selection.main.empty).toBe(true)
    expect(wrapper.emitted('open')).toBeUndefined()

    tapLink(view)

    expect(wrapper.emitted('open')).toHaveLength(1)
  })
})

describe('a copy from a text that is only read', () => {
  const DOC = 'up\n\n| Day | Low |\n| --- | --- |\n| Monday | 06:12 |\n\nend'

  const copyFrom = (view: EditorView, end: Node | null | undefined): Event => {
    const line = view.dom.querySelector('.cm-line')
    if (!line || !end) throw new Error('the editor drew nothing to select')
    touch(view, 0)
    document.getSelection()?.setBaseAndExtent(line, 0, end, 1)
    document.dispatchEvent(new Event('selectionchange'))
    const event = Object.assign(new Event('copy', { bubbles: true, cancelable: true }), {
      clipboardData: { clearData: vi.fn(), setData: vi.fn() },
    })
    line.dispatchEvent(event)
    return event
  }

  it('is left to the browser where the selection ends inside a table', () => {
    const { view } = mountEditor(DOC, true)

    const copy = copyFrom(view, view.dom.querySelector('.cm-table td'))

    expect(copy.defaultPrevented).toBe(false)
  })

  it('is the Markdown of the note elsewhere', () => {
    const { view } = mountEditor(DOC, true)
    view.dispatch({ selection: { anchor: 0, head: 2 } })

    const copy = copyFrom(view, view.dom.querySelector('.cm-line')?.firstChild)

    expect(copy.defaultPrevented).toBe(true)
  })
})
