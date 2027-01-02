/** Typing into a drawn table: what a cell writes back, and what the keys do. */
import { undo, redo } from '@codemirror/commands'
import { syntaxTree } from '@codemirror/language'
import { EditorView } from '@codemirror/view'
import { createEmptyRow, getCellLine, readCell, withColumn, writeCell } from '../lib/table'
import { isWritable } from './writable'

const getSpan = (frame: HTMLElement) => {
  const from = Number(frame.dataset['from'])
  const to = Number(frame.dataset['to'])
  return Number.isNaN(from) || Number.isNaN(to) ? null : { from, to }
}

const getCells = (frame: HTMLElement) => [
  ...frame.querySelectorAll<HTMLElement>('.cm-cell[data-from]'),
]

const getRange = (element: HTMLElement) => {
  const from = Number(element.dataset['from'])
  const to = Number(element.dataset['to'])
  return Number.isNaN(from) || Number.isNaN(to) ? null : { from, to }
}

const keep = (view: EditorView, element: HTMLElement) => {
  const range = getRange(element)
  if (!range || !isWritable(view.state)) return
  const text = writeCell(element.textContent ?? '')
  if (view.state.doc.sliceString(range.from, range.to) === text) return
  view.dispatch({
    changes: { from: range.from, to: range.to, insert: text },
    userEvent: 'input.type',
  })
}

const focus = (element: HTMLElement | undefined) => {
  if (!element) return
  element.focus()
  const selection = element.ownerDocument.defaultView?.getSelection()
  if (!selection) return
  const range = element.ownerDocument.createRange()
  range.selectNodeContents(element)
  range.collapse(false)
  selection.removeAllRanges()
  selection.addRange(range)
}

const countColumns = (frame: HTMLElement) => frame.querySelectorAll('thead .cm-cell').length

function appendRow(view: EditorView, position: number, columns: number) {
  const { state } = view
  const line = state.doc.lineAt(position)
  const node = syntaxTree(state).resolveInner(line.to, -1)
  let row = node
  while (row.parent && row.parent.name !== 'Table') row = row.parent
  const prefix = row.parent ? state.sliceDoc(line.from, row.from) : ''
  return { from: line.to, insert: createEmptyRow(columns, prefix) }
}

const grow = (frame: HTMLElement, view: EditorView) => {
  const where = getSpan(frame)
  if (!where) return null
  return {
    row: () => ({
      changes: appendRow(view, where.to, countColumns(frame)),
    }),
    column: () => ({
      changes: {
        from: where.from,
        to: where.to,
        insert: withColumn(view.state.doc.sliceString(where.from, where.to)),
      },
    }),
  }
}

function listenForInput(frame: HTMLElement, view: EditorView): void {
  let composing: HTMLElement | null = null
  frame.addEventListener('compositionstart', (event) => {
    composing = (event.target as HTMLElement).closest<HTMLElement>('.cm-cell')
  })
  const onFinish = (event: Event) => {
    if (!composing || event.target !== composing) return
    const cell = composing
    composing = null
    keep(view, cell)
  }
  frame.addEventListener('compositionend', onFinish)
  frame.addEventListener('focusout', onFinish)
  frame.addEventListener('input', (event) => {
    const cell = (event.target as HTMLElement).closest<HTMLElement>('.cm-cell')
    if (cell && cell !== composing && !(event as InputEvent).isComposing) keep(view, cell)
  })
}

/** Tab moves between cells and adds a row from the last cell. Escape leaves the table. */
export const listen = (frame: HTMLElement, view: EditorView) => {
  listenForInput(frame, view)
  frame.addEventListener('mousedown', (event) => {
    if ((event.target as HTMLElement).closest('button')) event.preventDefault()
  })

  frame.addEventListener('click', (event) => {
    const button = (event.target as HTMLElement).closest('button')
    if (!button) return
    const more = grow(frame, view)
    if (!more) return
    if (button.classList.contains('cm-add-row')) view.dispatch(more.row())
    if (button.classList.contains('cm-add-column')) view.dispatch(more.column())
  })

  frame.addEventListener('paste', (event) => {
    const clipboard = (event as ClipboardEvent).clipboardData
    if (!clipboard) return
    event.preventDefault()
    const text = getCellLine(clipboard.getData('text/plain'))
    frame.ownerDocument.execCommand('insertText', false, text)
  })

  frame.addEventListener('keydown', (event) => {
    if (!event.isComposing) handleCellKeydown(event, frame, view)
  })
}

function applyHistory(event: KeyboardEvent, cell: HTMLElement, view: EditorView): void {
  event.preventDefault()
  const command = event.shiftKey ? redo : undo
  if (!command(view)) return
  const range = getRange(cell)
  if (range && cell.isConnected) {
    cell.textContent = readCell(view.state.sliceDoc(range.from, range.to))
    focus(cell)
  }
}

function handleCellKeydown(event: KeyboardEvent, frame: HTMLElement, view: EditorView): void {
  const cell = (event.target as HTMLElement).closest<HTMLElement>('.cm-cell')
  if (!cell) return
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'z') {
    applyHistory(event, cell, view)
    return
  }

  if (event.key === 'Escape') {
    event.preventDefault()
    const range = getRange(cell)
    if (range) view.dispatch({ selection: { anchor: view.state.doc.lineAt(range.to).to } })
    view.focus()
    return
  }

  if (event.key === 'Enter') {
    event.preventDefault()
    const cells = getCells(frame)
    const columns = countColumns(frame)
    const below = cells[cells.indexOf(cell) + columns]
    if (below) focus(below)
    return
  }

  if (event.key === 'Tab') moveToCell(event, cell, frame, view)
}

function moveToCell(
  event: KeyboardEvent,
  cell: HTMLElement,
  frame: HTMLElement,
  view: EditorView,
): void {
  event.preventDefault()
  const cells = getCells(frame)
  const pos = cells.indexOf(cell)

  if (event.shiftKey) {
    focus(cells[Math.max(pos - 1, 0)])
    return
  }
  if (pos < cells.length - 1) {
    focus(cells[pos + 1])
    return
  }

  const range = getRange(cell)
  if (!range) return
  view.dispatch({ changes: appendRow(view, range.to, countColumns(frame)) })
  focus(getCells(frame)[pos + 1])
}
