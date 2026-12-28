/** The plain text editor over one element: a real CodeMirror view, with only the edit callback a stand-in. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { runScopeHandlers } from '@codemirror/view'
import { createTextView, type TextView } from './createTextView'

let parent: HTMLElement
let created: TextView[] = []

const create = (
  text: string,
  settings?: Parameters<typeof createTextView>[2],
  onEdit = vi.fn(),
) => {
  parent = document.createElement('div')
  document.body.append(parent)
  const textView = createTextView(parent, text, settings, onEdit)
  created.push(textView)
  return { textView, onEdit }
}

afterEach(() => {
  for (const one of created) one.destroy()
  created = []
  parent.remove()
})

const typeAtEnd = ({ view }: TextView, text: string) =>
  view.dispatch({ changes: { from: view.state.doc.length, insert: text } })

const press = ({ view }: TextView, key: string) =>
  runScopeHandlers(
    view,
    new KeyboardEvent('keydown', { key, ctrlKey: true, bubbles: true, cancelable: true }),
    'editor',
  )

const hasLineNumbers = () => parent.querySelector('.cm-lineNumbers') !== null

const hasSoftWrap = () => parent.querySelector('.cm-content.cm-lineWrapping') !== null

describe('the settings a text editor opens with', () => {
  it('show no line numbers and wrap long lines where the window gives none', () => {
    create('Milk\nBread\n', undefined)

    expect(hasLineNumbers()).toBe(false)
    expect(hasSoftWrap()).toBe(true)
  })

  it('show the line numbers and the wrapping the window gives', () => {
    create('Milk\nBread\n', { lineNumbers: true, softWrap: false })

    expect(hasLineNumbers()).toBe(true)
    expect(hasSoftWrap()).toBe(false)
  })
})

describe('the settings a text editor takes while it is open', () => {
  it('switch the line numbers and the wrapping on', () => {
    const { textView } = create('Milk\nBread\n', { lineNumbers: false, softWrap: false })

    textView.applySettings({ lineNumbers: true, softWrap: true })

    expect(hasLineNumbers()).toBe(true)
    expect(hasSoftWrap()).toBe(true)
  })

  it('switch the line numbers and the wrapping off', () => {
    const { textView } = create('Milk\nBread\n', { lineNumbers: true, softWrap: true })

    textView.applySettings({ lineNumbers: false, softWrap: false })

    expect(hasLineNumbers()).toBe(false)
    expect(hasSoftWrap()).toBe(false)
  })

  it('leave the text and the callback of an edit alone', () => {
    const { textView, onEdit } = create('Milk\n', { lineNumbers: false, softWrap: true })

    textView.applySettings({ lineNumbers: true, softWrap: false })

    expect(textView.document.getText()).toBe('Milk\n')
    expect(onEdit).not.toHaveBeenCalled()
  })
})

describe('the text in a text editor', () => {
  it('is named Text for a screen reader', () => {
    create('Milk\n')

    const content = parent.querySelector('.cm-content')
    expect(content?.getAttribute('aria-label')).toBe('Text')
  })

  it('reports each edit of the person, and nothing else', () => {
    const { textView, onEdit } = create('Milk\nBread\n')

    textView.view.dispatch({ selection: { anchor: 3 } })
    expect(onEdit).not.toHaveBeenCalled()

    typeAtEnd(textView, 'Eggs\n')
    expect(onEdit).toHaveBeenCalledTimes(1)

    textView.document.replace('Tea\n')
    expect(textView.document.getText()).toBe('Tea\n')
    expect(onEdit).toHaveBeenCalledTimes(1)
  })

  it('takes back the last edit with the undo key', () => {
    const { textView } = create('Milk\n')
    typeAtEnd(textView, 'Bread\n')

    press(textView, 'z')

    expect(textView.document.getText()).toBe('Milk\n')
  })

  it('selects all of it with the select-all key', () => {
    const { textView } = create('Milk\nBread\n')

    press(textView, 'a')

    const { from, to } = textView.view.state.selection.main
    expect([from, to]).toStrictEqual([0, 11])
  })

  it('reports the undo of a text that replaced it', () => {
    const { textView, onEdit } = create('Milk\n')
    textView.document.replace('Tea\n')

    press(textView, 'z')

    expect(textView.document.getText()).toBe('Milk\n')
    expect(onEdit).toHaveBeenCalledTimes(1)
  })
})

describe('a text editor that is destroyed', () => {
  it('leaves nothing of itself in the element it was drawn in', () => {
    const { textView } = create('Milk\n')
    expect(parent.querySelector('.cm-editor')).not.toBeNull()

    textView.destroy()

    expect(parent.querySelector('.cm-editor')).toBeNull()
  })
})
