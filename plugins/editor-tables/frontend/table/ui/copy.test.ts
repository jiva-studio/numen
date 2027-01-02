import { afterEach, describe, expect, it } from 'vitest'
import { EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { copySelection } from './copy'

let view: EditorView | undefined

afterEach(() => {
  document.getSelection()?.removeAllRanges()
  view?.destroy()
})

function copyFromTable(isReadOnly: boolean): boolean {
  view = new EditorView({
    parent: document.body,
    state: EditorState.create({
      doc: 'Day',
      extensions: [copySelection, EditorState.readOnly.of(isReadOnly)],
    }),
  })
  const line = view.contentDOM.querySelector('.cm-line')
  if (!line) throw new Error('the editor drew no line')
  const table = document.createElement('div')
  table.className = 'cm-table'
  table.textContent = 'Monday'
  view.contentDOM.appendChild(table)
  document.getSelection()?.setBaseAndExtent(line, 0, table, 1)
  const event = new Event('copy', { bubbles: true, cancelable: true })
  line.dispatchEvent(event)
  return event.defaultPrevented
}

describe('copying a table', () => {
  it('leaves a selection ending inside a read-only table to the browser', () => {
    expect(copyFromTable(true)).toBe(false)
  })
})
