/**
 * A table drawn as a table.
 *
 * The grid's position is kept on its own element: a widget receives only what it draws.
 */
import { doc } from '@numen/ui'
import type { ChangeDesc, EditorState } from '@codemirror/state'
import { EditorView, WidgetType } from '@codemirror/view'
import type { SyntaxNode } from '@lezer/common'
import { listen } from './cells'
import { isWritable } from './writable'
import { t } from '../lib/t'
import { readCell, readTable, getRows, type Cell, type Row, type Table } from '../lib/table'

class Grid extends WidgetType {
  constructor(
    readonly table: Table,
    /** Whether the editor takes typing at all. A read-only table is read. */
    readonly isWritable: boolean,
  ) {
    super()
  }

  override eq(other: Grid) {
    return (
      other.table.from === this.table.from &&
      other.table.source === this.table.source &&
      other.isWritable === this.isWritable
    )
  }

  toDOM(view: EditorView) {
    const frame = doc.createElement('div')
    frame.className = 'cm-table'
    this.paint(frame)
    listen(frame, view)
    return frame
  }

  override updateDOM(frame: HTMLElement) {
    const viewElement = [...frame.querySelectorAll<HTMLElement>('.cm-cell')]
    const rows = getRows(this.table)
    const cells = rows.flat()

    if (
      viewElement.length !== cells.length ||
      Boolean(frame.querySelector('button')) !== this.isWritable
    ) {
      this.paint(frame)
      return true
    }

    measureSpan(frame, this.table)

    viewElement.forEach((element, index) => {
      const cell = cells[index]
      place(element, cell ?? null, this.isWritable, this.table)
      if (cell) updateText(element, cell)
    })
    return true
  }

  private paint(frame: HTMLElement) {
    const table = doc.createElement('table')

    const draw = (row: Row, index: number, tag: 'th' | 'td') => {
      const line = doc.createElement('tr')
      line.dataset['row'] = String(index)
      row.forEach((cell, column) => {
        const element = doc.createElement(tag)
        line.appendChild(element)
        element.className = 'cm-cell'
        element.dataset['column'] = String(column)
        const align = this.table.align[column]
        if (align === 'centre') element.style.textAlign = 'center'
        else if (align === 'start' || align === 'end') element.style.textAlign = align
        place(element, cell, this.isWritable, this.table)
        if (cell) element.textContent = readCell(cell.text)
      })
      return line
    }

    const top = doc.createElement('thead')
    const rest = doc.createElement('tbody')
    getRows(this.table).forEach((row, index) => {
      if (index === 0) top.appendChild(draw(row, index, 'th'))
      else rest.appendChild(draw(row, index, 'td'))
    })
    table.append(top, rest)
    const body = doc.createElement('div')
    body.className = 'cm-table-body'
    body.append(table)
    const content = doc.createElement('div')
    content.className = 'cm-scroll-content'
    content.append(body)
    const scroll = doc.createElement('div')
    scroll.className = 'cm-table-scroll cm-scroll-block'
    scroll.append(content)

    frame.replaceChildren(scroll)
    if (this.isWritable) {
      body.append(createAddButton('cm-add-column'))
      frame.append(createAddButton('cm-add-row'))
    }
    measureSpan(frame, this.table)
  }
}

const measureSpan = (frame: HTMLElement, table: Table) => {
  frame.dataset['from'] = String(table.from)
  frame.dataset['to'] = String(table.to)
}

const createAddButton = (name: string) => {
  const button = doc.createElement('button')
  button.className = name
  button.setAttribute(
    'aria-label',
    t(name === 'cm-add-column' ? 'table.addColumn' : 'table.addRow'),
  )
  button.textContent = '+'
  return button
}

function updateText(element: HTMLElement, cell: Cell): void {
  const text = readCell(cell.text)
  if (element.textContent === text) return
  const root = element.getRootNode()
  const active =
    root instanceof ShadowRoot ? root.activeElement : element.ownerDocument.activeElement
  if (element !== active && !element.matches(':focus')) element.textContent = text
}

const place = (element: HTMLElement, cell: Cell | null, isWritable: boolean, table: Table) => {
  if (!cell || !isWritable) {
    element.removeAttribute('contenteditable')
    element.removeAttribute('aria-label')
    delete element.dataset['from']
    delete element.dataset['to']
    return
  }
  if (element.getAttribute('contenteditable') !== 'plaintext-only') {
    element.setAttribute('contenteditable', 'plaintext-only')
  }
  const column = Number(element.dataset['column'])
  const row = Number(element.parentElement?.dataset['row'])
  const heading = table.head[column]?.text
  const label = heading || `${t('table.column')} ${column + 1}`
  const description = row > 0 ? `${label}, ${t('table.row')} ${row}` : label
  if (element.getAttribute('aria-label') !== description)
    element.setAttribute('aria-label', description)
  element.dataset['from'] = String(cell.from)
  element.dataset['to'] = String(cell.to)
}

const shiftCells = (row: Row, delta: number): Row =>
  row.map((cell) => (cell ? { ...cell, from: cell.from + delta, to: cell.to + delta } : null))

/** The same widget, standing where the changes have carried the table. Other widgets are returned unchanged. */
export const moveBlock = (widget: WidgetType, changes: ChangeDesc): WidgetType => {
  if (!(widget instanceof Grid)) return widget
  const table = widget.table
  const delta = changes.mapPos(table.from, 1) - table.from
  if (delta === 0) return widget
  return new Grid(
    {
      ...table,
      from: table.from + delta,
      to: table.to + delta,
      head: shiftCells(table.head, delta),
      body: table.body.map((row) => shiftCells(row, delta)),
    },
    widget.isWritable,
  )
}

/** The widget drawn where a table is written. */
export const getGrid = (state: EditorState, node: SyntaxNode) =>
  new Grid(readTable(state, node), isWritable(state))
