/**
 * A table, as it is written.
 *
 * Reading gives every cell the stretch of the file it is written in, so what
 * is typed into a cell can be written back over that stretch alone. A cell
 * holds one line: a pipe in one is escaped, a line break becomes a space.
 */
import type { EditorState } from '@codemirror/state'
import type { SyntaxNode } from '@lezer/common'
import { getWidth } from './width'

type Align = 'none' | 'start' | 'centre' | 'end'

/** One cell, and where it is written. */
export interface Cell {
  readonly from: number
  readonly to: number
  readonly text: string
}

/** A row can be short. Where a column has nothing written, it has no cell. */
export type Row = readonly (Cell | null)[]

export interface Table {
  readonly from: number
  readonly to: number
  readonly source: string
  readonly align: readonly Align[]
  readonly head: Row
  readonly body: readonly Row[]
}

const getAlignment = (text: string): Align[] => {
  const parts = text.replace(/^\|/, '').replace(/\|$/, '').split('|')
  return parts.map((part) => {
    const content = part.trim()
    const start = content.startsWith(':')
    const end = content.endsWith(':')
    if (start && end) return 'centre'
    if (start) return 'start'
    if (end) return 'end'
    return 'none'
  })
}

const getCells = (state: EditorState, row: SyntaxNode): Cell[] => {
  const cells: Cell[] = []
  let emptyFrom: number | null = null

  for (let child = row.firstChild; child; child = child.nextSibling) {
    if (child.name === 'TableCell') {
      cells.push({
        from: child.from,
        to: child.to,
        text: state.doc.sliceString(child.from, child.to),
      })
      emptyFrom = null
      continue
    }
    if (emptyFrom !== null) {
      const pos = Math.min(emptyFrom + 1, child.from)
      cells.push({ from: pos, to: pos, text: '' })
    }
    emptyFrom = child.to
  }
  return cells
}

/** The structure of the table under `node`, and where every part of it is written. */
export const readTable = (state: EditorState, node: SyntaxNode): Table => {
  let head: Cell[] = []
  const body: Cell[][] = []
  let align: Align[] = []

  for (let child = node.firstChild; child; child = child.nextSibling) {
    if (child.name === 'TableHeader') head = getCells(state, child)
    else if (child.name === 'TableRow') body.push(getCells(state, child))
    else if (child.name === 'TableDelimiter')
      align = getAlignment(state.doc.sliceString(child.from, child.to))
  }

  return {
    from: node.from,
    to: node.to,
    source: state.doc.sliceString(node.from, node.to),
    align,
    head,
    body,
  }
}

/** Every row, head first, each as wide as the table. */
export const getRows = (table: Table): Row[] => {
  const width = getWidth(table)
  const pad = (row: Row): Row => Array.from({ length: width }, (_, column) => row[column] ?? null)
  return [pad(table.head), ...table.body.map(pad)]
}

/** What a cell reads as. */
export const readCell = (text: string): string =>
  text.replace(/\\\|/g, '|').replace(/\\\\/g, '\\').trim()

/** A cell holds a single line of plain text. */
export const getCellLine = (text: string): string =>
  text
    .replace(/(?:[ \t]|\r?\n)+/g, (run) => {
      const breaks = run.split('\n').length - 1
      return breaks === 0 ? run : ' '.repeat(breaks)
    })
    .trim()

/** What typing in a cell writes. */
export const writeCell = (text: string): string =>
  getCellLine(text).replace(/\\/g, '\\\\').replace(/\|/g, '\\|')

/** A row of empty cells, written under the table. */
export const createEmptyRow = (width: number, prefix = ''): string =>
  `\n${prefix}|${' |'.repeat(width)}`

/**
 * The table with one more column.
 *
 * Every line gains an empty cell at its end, and the row of dashes gains a
 * column of dashes. A line that carried no pipe at its end gets one, which is
 * the only way an empty last cell can be written.
 */
export const withColumn = (source: string): string =>
  source
    .split('\n')
    .map((line, index) => {
      const dashes = index === 1
      const content = line.trimEnd()
      if (!content) return line
      const closed = content.endsWith('|') ? content : `${content}${dashes ? '|' : ' |'}`
      return dashes ? `${closed}---|` : `${closed} |`
    })
    .join('\n')
