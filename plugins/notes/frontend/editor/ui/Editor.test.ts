/**
 * What the component does with what it is handed, and what it returns.
 *
 * The view is found through the DOM. The tests hold the component to its
 * props, its model, its events and what it exposes.
 */
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { undo } from '@codemirror/commands'
import { syntaxTree } from '@codemirror/language'
import { EditorSelection, StateField, Text } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import Editor from './Editor.vue'
import { changeMarks, type EditorChange } from '../lib/change/change'
import { addressOpener, addressResolver } from '../lib/outside'

type Props = InstanceType<typeof Editor>['$props']
type EditorHandle = {
  focus: () => void
  measure: () => void
  reveal: (line: number) => Promise<void>
}

const renderedViews: { unmount: () => void }[] = []

const editor = (props: Partial<Props> = {}) => {
  const wrapper = mount(Editor, { attachTo: document.body, props })
  renderedViews.push(wrapper)
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  return { wrapper, view, exposed: wrapper.vm as unknown as EditorHandle }
}

const getCaret = (view: EditorView) => {
  const line = view.state.doc.lineAt(view.state.selection.main.head)
  return { line: line.number, column: view.state.selection.main.head - line.from }
}

const getChangeMarks = (view: EditorView) => {
  const found: { from: number; to: number; mark: string | null }[] = []
  view.state.field(changeMarks).decorations.between(0, view.state.doc.length, (from, to, deco) => {
    found.push({ from, to, mark: (deco.spec as { class?: string }).class ?? null })
  })
  return found
}

const setCaret = (view: EditorView, line: number, column: number) => {
  const pos = view.state.doc.line(line).from + column
  view.dispatch({ selection: EditorSelection.single(pos) })
}

const chord = (on: EventTarget, modifiers: KeyboardEventInit = { ctrlKey: true }) => {
  const key = new KeyboardEvent('keydown', {
    key: 's',
    code: 'KeyS',
    keyCode: 83,
    bubbles: true,
    cancelable: true,
    ...modifiers,
  })
  on.dispatchEvent(key)
  return key
}

afterEach(() => {
  while (renderedViews.length) renderedViews.pop()?.unmount()
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

describe('the text', () => {
  it('is what the component was given', () => {
    expect(editor({ modelValue: '# Entropy\n' }).view.state.doc.toString()).toBe('# Entropy\n')
  })

  it('is replaced by text put in from outside', async () => {
    const { wrapper, view } = editor({ modelValue: 'first' })
    await wrapper.setProps({ modelValue: 'second' })
    expect(view.state.doc.toString()).toBe('second')
  })

  it('is given back as it is typed', () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    view.dispatch({ changes: { from: 3, insert: ' two' }, userEvent: 'input.type' })
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['one two'])
  })

  it('is given back once for one thing typed', () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    view.dispatch({ changes: { from: 3, insert: ' two' }, userEvent: 'input.type' })
    expect(wrapper.emitted('update:modelValue')).toHaveLength(1)
  })
})

describe('the echo of what was typed', () => {
  const echoFailures: unknown[] = []

  afterEach(() => {
    expect(echoFailures).toEqual([])
    echoFailures.length = 0
  })

  /** A parent that hands every emitted value straight back as the prop. */
  const echoing = (modelValue: string, normalise = (value: string) => value) => {
    const handle = editor({
      modelValue,
      'onUpdate:modelValue': (value: string) => {
        handle.wrapper.setProps({ modelValue: normalise(value) }).catch((error: unknown) => {
          echoFailures.push(error)
        })
      },
    } as Partial<Props>)
    return handle
  }

  const type = (view: EditorView, insert: string) =>
    view.dispatch({ changes: { from: view.state.doc.length, insert }, userEvent: 'input.type' })

  it('serialises the document once for one thing typed', async () => {
    const { view } = echoing('one')
    const serialise = vi.spyOn(Text.prototype, 'toString')
    type(view, ' two')
    await flushPromises()
    expect(serialise).toHaveBeenCalledTimes(1)
  })

  it('is applied when the parent returns a different string', async () => {
    const { view } = echoing('one', (value) => value.toUpperCase())
    type(view, ' two')
    await flushPromises()
    expect(view.state.doc.toString()).toBe('ONE TWO')
  })

  it('is applied when text arrives from outside after typing', async () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    type(view, ' two')
    await wrapper.setProps({ modelValue: 'three' })
    expect(view.state.doc.toString()).toBe('three')
  })

  it('leaves undo working after the echo', async () => {
    const { view } = echoing('one')
    type(view, ' two')
    await flushPromises()
    undo(view)
    expect(view.state.doc.toString()).toBe('one')
  })

  it('does nothing when the prop is set to the string last emitted', async () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    type(view, ' two')
    await wrapper.setProps({ modelValue: 'one two' })
    const dispatch = vi.spyOn(view, 'dispatch')
    const serialise = vi.spyOn(Text.prototype, 'toString')
    await wrapper.setProps({ modelValue: 'one two' })
    expect(dispatch).not.toHaveBeenCalled()
    expect(serialise).not.toHaveBeenCalled()
  })
})

describe('a document put in from outside', () => {
  it('is no step to undo', async () => {
    const { wrapper, view } = editor({ modelValue: 'what was read' })
    await wrapper.setProps({ modelValue: 'what is on disk' })

    undo(view)
    expect(view.state.doc.toString()).toBe('what is on disk')
  })

  it('leaves what was typed before it undoable', () => {
    const { view } = editor({ modelValue: 'one' })
    view.dispatch({ changes: { from: 3, insert: ' two' }, userEvent: 'input.type' })

    undo(view)
    expect(view.state.doc.toString()).toBe('one')
  })

  it('keeps the caret on its line when the lines above it move', async () => {
    const { wrapper, view } = editor({ modelValue: 'one\ntwo\nthree' })
    setCaret(view, 3, 2)

    await wrapper.setProps({ modelValue: 'one, and a good deal more of it\ntwo\nthree' })
    expect(getCaret(view)).toEqual({ line: 3, column: 2 })
  })

  it('puts the caret at the end of a line that no longer reaches it', async () => {
    const { wrapper, view } = editor({ modelValue: 'one\ntwo and more\nthree' })
    setCaret(view, 2, 11)

    await wrapper.setProps({ modelValue: 'one\ntwo\nthree' })
    expect(getCaret(view)).toEqual({ line: 2, column: 3 })
  })

  it('keeps both ends of a selection', async () => {
    const { wrapper, view } = editor({ modelValue: 'one\ntwo\nthree' })
    const anchor = view.state.doc.line(1).from + 1
    const head = view.state.doc.line(3).from + 4
    view.dispatch({ selection: EditorSelection.single(anchor, head) })

    await wrapper.setProps({ modelValue: 'one, and a good deal more of it\ntwo\nthree' })

    const range = view.state.selection.main
    expect(view.state.doc.lineAt(range.anchor).number).toBe(1)
    expect(range.anchor - view.state.doc.line(1).from).toBe(1)
    expect(view.state.doc.lineAt(range.head).number).toBe(3)
    expect(range.head - view.state.doc.line(3).from).toBe(4)
  })
})

describe('what it will not be typed into', () => {
  it('is editable currently', () => {
    const { view } = editor({ modelValue: 'one' })
    expect(view.state.readOnly).toBe(false)
    expect(view.state.facet(EditorView.editable)).toBe(true)
  })

  it('is neither editable nor writable when it is read only', () => {
    const { view } = editor({ modelValue: 'one', isReadonly: true })
    expect(view.state.readOnly).toBe(true)
    expect(view.state.facet(EditorView.editable)).toBe(false)
  })

  it('is closed and opened again while active', async () => {
    const { wrapper, view } = editor({ modelValue: 'one' })

    await wrapper.setProps({ isReadonly: true })
    expect(view.state.readOnly).toBe(true)
    expect(view.state.facet(EditorView.editable)).toBe(false)

    await wrapper.setProps({ isReadonly: false })
    expect(view.state.readOnly).toBe(false)
    expect(view.state.facet(EditorView.editable)).toBe(true)
  })

  it('holds the text it was given while it is read only', async () => {
    const { wrapper, view } = editor({ modelValue: 'first', isReadonly: true })
    await wrapper.setProps({ modelValue: 'second' })
    expect(view.state.doc.toString()).toBe('second')
  })
})

describe('a change something other than the reader is making', () => {
  const DOC = 'the cat sat on the mat'
  const CHANGE: EditorChange = { id: 'one', from: 4, to: 7, text: 'dog' }

  it('is not drawn while the component receives none', () => {
    expect(getChangeMarks(editor({ modelValue: DOC }).view)).toEqual([])
  })

  it('marks the stretch that is about to change', () => {
    const { view } = editor({ modelValue: DOC, change: CHANGE })
    expect(getChangeMarks(view)).toEqual([{ from: 4, to: 7, mark: 'cm-changing' }])
  })

  it('is shown once the text arrives by the ordinary route', async () => {
    const { wrapper, view } = editor({ modelValue: DOC, change: CHANGE })
    await wrapper.setProps({ modelValue: 'the dog sat on the mat' })
    expect(getChangeMarks(view)).toEqual([{ from: 4, to: 7, mark: null }])
  })

  it('is dropped whole when there is no longer a change', async () => {
    const { wrapper, view } = editor({ modelValue: DOC, change: CHANGE })
    await wrapper.setProps({ change: null })
    expect(getChangeMarks(view)).toEqual([])
  })

  it('is drawn where a second change remains and not where the first did', async () => {
    const { wrapper, view } = editor({ modelValue: DOC, change: CHANGE })
    await wrapper.setProps({ change: { id: 'two', from: 12, to: 14, text: 'under' } })
    expect(getChangeMarks(view)).toEqual([{ from: 12, to: 14, mark: 'cm-changing' }])
  })

  it('writes none of the text itself', async () => {
    const { wrapper, view } = editor({ modelValue: DOC, change: CHANGE })
    await wrapper.setProps({ change: { id: 'two', from: 0, to: 22, text: 'something else' } })
    await wrapper.setProps({ change: null })

    expect(view.state.doc.toString()).toBe(DOC)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('leaves nothing behind when it is never made', async () => {
    const { wrapper, view } = editor({ modelValue: DOC, change: CHANGE })
    await wrapper.setProps({ change: null })

    expect(view.state.doc.toString()).toBe(DOC)
    expect(view.contentDOM.querySelector('.cm-changing')).toBe(null)
  })
})

describe('an address in the text', () => {
  it('is emitted when something follows it', () => {
    const { wrapper, view } = editor({ modelValue: '<https://example.invalid>' })
    view.state.facet(addressOpener)('https://example.invalid')
    expect(wrapper.emitted('open')).toEqual([['https://example.invalid']])
  })

  it('is not emitted until something follows one', () => {
    expect(editor({ modelValue: 'go [there](note.md)' }).wrapper.emitted('open')).toBeUndefined()
  })

  it('is what the caller makes of it', () => {
    const { view } = editor({
      modelValue: 'go [there](note.md)',
      resolve: (address: string) => `vault://${address}`,
    })
    expect(view.state.facet(addressResolver)('note.md')).toBe('vault://note.md')
  })

  it('remains as it was written where the caller makes nothing of it', () => {
    expect(editor({ modelValue: 'go' }).view.state.facet(addressResolver)('note.md')).toBe(
      'note.md',
    )
  })
})

describe('what a parent can ask for', () => {
  it('is the caret', () => {
    const { view, exposed } = editor({ modelValue: 'one' })
    exposed.focus()
    expect(document.activeElement).toBe(view.contentDOM)
  })

  it('is a line, with the caret put on it', async () => {
    const { view, exposed } = editor({ modelValue: 'one\ntwo\nthree' })

    await exposed.reveal(2)
    expect(view.state.selection.main.head).toBe(view.state.doc.line(3).from)
  })

  const NOTE = '---\ntitle: demo\n---\n# Heading\n\nprose\n- [ ] the task\nafter'

  it('is the line of the file, with the frontmatter counted', async () => {
    const { view, exposed } = editor({ modelValue: NOTE })

    await exposed.reveal(6)
    expect(view.state.selection.main.head).toBe(view.state.doc.line(7).from)
    expect(view.state.doc.lineAt(view.state.selection.main.head).text).toBe('- [ ] the task')
  })

  it('moves a caret that was elsewhere onto the line', async () => {
    const { view, exposed } = editor({ modelValue: NOTE })
    setCaret(view, 8, 3)

    await exposed.reveal(6)
    expect(view.state.selection.main.head).toBe(view.state.doc.line(7).from)
  })

  it('keeps the line when the text is set again right after', async () => {
    const { wrapper, view, exposed } = editor({ modelValue: NOTE })

    await exposed.reveal(6)
    await wrapper.setProps({ modelValue: `${NOTE}\nmore` })

    expect(view.state.doc.lineAt(view.state.selection.main.head).number).toBe(7)
  })

  it('waits for the text of an editor that holds none, then shows the line', async () => {
    const { wrapper, view, exposed } = editor({ modelValue: '' })
    let isSettled = false
    const revealed = exposed.reveal(6).then(() => {
      isSettled = true
    })
    await flushPromises()
    expect(isSettled).toBe(false)

    await wrapper.setProps({ modelValue: NOTE })
    await revealed

    expect(view.state.doc.lineAt(view.state.selection.main.head).text).toBe('- [ ] the task')
  })

  it('settles the request of an editor that is taken away before it has text', async () => {
    const { wrapper, exposed } = editor({ modelValue: '' })
    const revealed = exposed.reveal(2)

    wrapper.unmount()

    await expect(revealed).resolves.toBeUndefined()
  })

  it('is a measurement, for an editor that was drawn out of sight', () => {
    const measure = vi.spyOn(EditorView.prototype, 'requestMeasure')
    const { exposed } = editor({ modelValue: 'one' })

    const before = measure.mock.calls.length
    exposed.measure()
    expect(measure.mock.calls.length).toBe(before + 1)
  })
})

describe('the chord that keeps the text', () => {
  it('reaches the outside', () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    chord(view.contentDOM)
    expect(wrapper.emitted('save')).toEqual([[]])
  })

  it('is answered by the editor, so nothing behind it receives the key', () => {
    const { view } = editor({ modelValue: 'one' })
    expect(chord(view.contentDOM).defaultPrevented).toBe(true)
  })

  it('leaves the text as it was', () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    chord(view.contentDOM)
    expect(view.state.doc.toString()).toBe('one')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('is the chord and not the letter in it', () => {
    const { wrapper, view } = editor({ modelValue: 'one' })
    chord(view.contentDOM, {})
    expect(wrapper.emitted('save')).toBeUndefined()
  })

  it('is heard by the editor the caret is in and by no other', () => {
    const one = editor({ modelValue: 'one' })
    const two = editor({ modelValue: 'two' })

    chord(one.view.contentDOM)
    expect(one.wrapper.emitted('save')).toEqual([[]])
    expect(two.wrapper.emitted('save')).toBeUndefined()
  })

  it('is heard while the text will not be typed into', () => {
    const { wrapper, view } = editor({ modelValue: 'one', isReadonly: true })
    chord(view.contentDOM)
    expect(wrapper.emitted('save')).toEqual([[]])
  })

  it('is heard by no editor while the caret is in none of them', () => {
    const { wrapper } = editor({ modelValue: 'one' })
    chord(document.body)
    expect(wrapper.emitted('save')).toBeUndefined()
  })
})

describe('what the caller draws into the editor', () => {
  it('remains there alongside everything the editor is', () => {
    const counted = StateField.define({
      create: () => 0,
      update: (was) => was + 1,
    })

    const { view } = editor({ modelValue: 'one', extensions: counted })

    expect(view.state.field(counted)).toBe(0)
    view.dispatch({ changes: { from: 3, insert: ' two' } })
    expect(view.state.field(counted)).toBe(1)
    expect(view.state.doc.toString()).toBe('one two')
  })
})

describe('a document written in one language', () => {
  it('is markdown where no language is named', () => {
    const { view } = editor({ modelValue: '# A heading' })
    expect(syntaxTree(view.state).topNode.name).toBe('Document')
  })
})

describe('editor preferences reconfiguration', () => {
  it('reconfigures softWrap, lineNumbers, and tabSize when props change', async () => {
    const { wrapper, view } = editor({
      modelValue: 'one',
      isSoftWrap: true,
      hasLineNumbers: false,
      tabSize: 2,
    })

    expect(view.contentDOM.classList.contains('cm-lineWrapping')).toBe(true)
    expect(view.dom.querySelector('.cm-lineNumbers')).toBeNull()
    expect(view.state.tabSize).toBe(2)

    await wrapper.setProps({ isSoftWrap: false, hasLineNumbers: true, tabSize: 4 })

    expect(view.contentDOM.classList.contains('cm-lineWrapping')).toBe(false)
    expect(view.dom.querySelector('.cm-lineNumbers')).not.toBeNull()
    expect(view.state.tabSize).toBe(4)
  })
})
