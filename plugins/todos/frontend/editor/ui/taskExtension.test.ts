import { afterEach, describe, expect, it, vi } from 'vitest'
import { Compartment, EditorSelection, EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { editorNotePath } from '@numen/plugin-sdk'
import { t } from '../../lib/t'
import { createTaskExtension, type TaskExtensionDeps } from './taskExtension'

let view: EditorView | undefined

afterEach(() => {
  view?.destroy()
  view = undefined
})

function open(
  doc: string,
  path = 'Projects/Home.md',
  hideFields = false,
  implementation: TaskExtensionDeps['tick'] = async () => undefined,
) {
  const tick = vi.fn(implementation)
  const showError = vi.fn()
  view = new EditorView({
    state: EditorState.create({
      doc,
      extensions: [editorNotePath.of(path), createTaskExtension({ tick, hideFields, showError })],
    }),
    parent: document.body,
  })
  return { view, tick, showError }
}

const boxes = (root: EditorView) => [...root.dom.querySelectorAll<HTMLInputElement>('.cm-todo-box')]

describe('the task extension', () => {
  it('draws a checkbox in place of the marker and the box of a task line, ticked when it is done', () => {
    const { view: editor } = open('- [ ] write\n- [x] send\nplain')

    const drawn = boxes(editor)
    expect(drawn.map((one) => one.checked)).toEqual([false, true])
    expect(editor.dom.querySelector('.cm-content')?.textContent).toBe('writesendplain')
  })

  it('draws nothing in a fenced code block', () => {
    const { view: editor } = open('```\n- [ ] x\n```\n- [ ] y')

    expect(boxes(editor)).toHaveLength(1)
  })

  it('marks the fields and dims a completed task', () => {
    const { view: editor } = open(
      '- [x] (A) pay due:2026-11-20 +home @bank rec:1m pri:A done:2026-11-19',
    )

    const has = (name: string) => editor.dom.querySelector(`.${name}`)?.textContent
    expect(has('cm-todo-priority')).toBe('(A)')
    expect(has('cm-todo-due')).toBe('due:2026-11-20')
    expect(has('cm-todo-project')).toBe('+home')
    expect(has('cm-todo-context')).toBe('@bank')
    expect(has('cm-todo-recurrence')).toBe('rec:1m')
    expect(has('cm-todo-done-on')).toBe('done:2026-11-19')
    expect(editor.dom.querySelector('.cm-todo-line-done')).not.toBeNull()
  })

  it('hides the fields of a task line the cursor is not on and shows them on the line it is on', () => {
    const doc =
      '- [ ] plain\n- [ ] pay due:2026-11-20 +home @bank #port rec:1m pri:A done:2026-11-19'
    const { view: editor } = open(doc, 'Projects/Home.md', true)
    const content = () => editor.dom.querySelector('.cm-content')?.textContent

    expect(content()).toBe('plainpay')

    editor.dispatch({ selection: { anchor: doc.length } })
    expect(content()).toBe('plainpay due:2026-11-20 +home @bank #port rec:1m pri:A done:2026-11-19')
    expect(editor.state.doc.toString()).toBe(doc)

    editor.dispatch({ selection: { anchor: 0 } })
    expect(content()).toBe('plainpay')
  })

  it('keeps the fields in view when the fields are not hidden', () => {
    const { view: editor } = open('- [ ] pay due:2026-11-20 #port')

    expect(editor.dom.querySelector('.cm-content')?.textContent).toBe('pay due:2026-11-20 #port')
    expect(editor.dom.querySelector('.cm-todo-tag')?.textContent).toBe('#port')
  })

  it('does not dim an open task', () => {
    const { view: editor } = open('- [ ] pay')

    expect(editor.dom.querySelector('.cm-todo-line-done')).toBeNull()
  })

  it('follows the text as it changes', () => {
    const { view: editor } = open('plain')

    editor.dispatch({ changes: { from: 0, insert: '- [ ] ' } })

    expect(boxes(editor)).toHaveLength(1)
  })

  it('ticks the task of the line with the line number and its text when the box is clicked', () => {
    const { view: editor, tick } = open('intro\n- [ ] write due:2026-11-20')

    boxes(editor)[0]?.click()

    expect(tick).toHaveBeenCalledWith({
      path: 'Projects/Home.md',
      line: 2,
      isProseLine: true,
      raw: '- [ ] write due:2026-11-20',
      isDone: true,
    })
  })

  it('unticks a done task when its box is clicked', () => {
    const { view: editor, tick } = open('- [x] write')

    boxes(editor)[0]?.click()

    expect(tick).toHaveBeenCalledWith(expect.objectContaining({ line: 1, isDone: false }))
  })

  it('names the box by the text of its task', () => {
    const { view: editor } = open('- [ ] write the report due:2026-11-20')

    expect(boxes(editor)[0]?.getAttribute('aria-label')).toBe('write the report')
  })

  it('shows the error when the tick throws', async () => {
    const { view: editor, showError } = open('- [ ] write', 'Projects/Home.md', false, async () => {
      throw new Error('offline')
    })

    boxes(editor)[0]?.click()
    await vi.waitFor(() => expect(showError).toHaveBeenCalledWith(t('error.tickFailed')))
  })

  it('marks the box busy and ignores a second click while the tick runs', async () => {
    let finish: () => void = () => undefined
    const { view: editor, tick } = open(
      '- [ ] write',
      'Projects/Home.md',
      false,
      () => new Promise((resolve) => (finish = resolve)),
    )
    const box = boxes(editor)[0]

    box?.click()
    box?.click()
    expect(box?.getAttribute('aria-busy')).toBe('true')
    expect(tick).toHaveBeenCalledTimes(1)

    finish()
    await vi.waitFor(() => expect(box?.hasAttribute('aria-busy')).toBe(false))
  })

  it('leaves the box off where the editor holds no note of the vault', () => {
    const { view: editor } = open('- [ ] write', '')

    expect(boxes(editor)[0]?.disabled).toBe(true)
  })

  it('follows the editor when it turns read-only and back', () => {
    const readOnly = new Compartment()
    view = new EditorView({
      state: EditorState.create({
        doc: '- [ ] write',
        extensions: [
          editorNotePath.of('Home.md'),
          readOnly.of(EditorState.readOnly.of(false)),
          createTaskExtension({ tick: vi.fn(), hideFields: false, showError: vi.fn() }),
        ],
      }),
      parent: document.body,
    })
    expect(boxes(view)[0]?.disabled).toBe(false)

    view.dispatch({ effects: readOnly.reconfigure(EditorState.readOnly.of(true)) })
    expect(boxes(view)[0]?.disabled).toBe(true)

    view.dispatch({ effects: readOnly.reconfigure(EditorState.readOnly.of(false)) })
    expect(boxes(view)[0]?.disabled).toBe(false)
  })

  it('renders checkbox inputs that prevent default on mousedown and click, and reuses identical widgets', () => {
    const { view: editor } = open('- [ ] write\nplain')
    const initialBox = boxes(editor)[0]!

    expect(initialBox.type).toBe('checkbox')

    const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
    initialBox.dispatchEvent(down)
    expect(down.defaultPrevented).toBe(true)

    const click = new MouseEvent('click', { bubbles: true, cancelable: true })
    initialBox.dispatchEvent(click)
    expect(click.defaultPrevented).toBe(true)

    // Editing another line keeps the same TaskBox DOM node via eq().
    editor.dispatch({ changes: { from: editor.state.doc.length, insert: '!' } })
    expect(boxes(editor)[0]).toBe(initialBox)

    // Editing the task label updates aria-label via eq().
    editor.dispatch({ changes: { from: 6, to: 11, insert: 'draft' } })
    expect(boxes(editor)[0]?.getAttribute('aria-label')).toBe('draft')
  })

  it('handles indented tasks on later lines, leading hidden fields, and multiple selections', () => {
    const doc = 'plain\n  - [ ] +home\n- [ ] second @desk'
    view = new EditorView({
      state: EditorState.create({
        doc,
        extensions: [
          EditorState.allowMultipleSelections.of(true),
          editorNotePath.of('Projects/Home.md'),
          createTaskExtension({ tick: vi.fn(), hideFields: true, showError: vi.fn() }),
        ],
      }),
      parent: document.body,
    })

    expect(boxes(view)).toHaveLength(2)
    expect(view.dom.querySelector('.cm-content')?.textContent).toBe('plain  second')

    // Multi-selection on line 2 and line 3 reveals fields on both lines.
    const line2 = view.state.doc.line(2)
    const line3 = view.state.doc.line(3)
    view.dispatch({
      selection: EditorSelection.create([
        EditorSelection.cursor(line2.from),
        EditorSelection.cursor(line3.to),
      ]),
    })
    expect(view.dom.querySelector('.cm-content')?.textContent).toBe('plain  +homesecond @desk')
  })
})
