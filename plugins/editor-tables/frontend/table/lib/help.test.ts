import { syntaxTree } from '@codemirror/language'
import { describe, expect, it } from 'vitest'
import help from '../../../help/tables.md?raw'
import { createState } from './fixtures/state'
import { getRows, readCell, readTable } from './table'

const examples = [...help.matchAll(/^(`{3,})markdown\n([\s\S]*?)\n\1$/gmu)].map(
  (match) => match[2]!,
)

function read(text: string) {
  const state = createState(text)
  const node = syntaxTree(state).topNode.getChild('Table')
  if (!node) return undefined
  const table = readTable(state, node)
  const cells = getRows(table).map((row) => row.map((cell) => readCell(cell?.text ?? '')))
  return { align: table.align, cells }
}

describe('the examples of the help of tables', () => {
  it('reads the alignment and the cells', () => {
    expect(examples.map(read)).toEqual([
      {
        align: ['none', 'end', 'centre'],
        cells: [
          ['Station', 'Depth (m)', 'Time'],
          ['North shore', '1.2', '08:00'],
          ['Pier', '4.5', '09:30'],
        ],
      },
      {
        align: ['none', 'none'],
        cells: [
          ['Command', 'Meaning'],
          ['a | b', 'either one'],
        ],
      },
    ])
  })

  it('reads a left colon and a table with no outer pipes', () => {
    expect(read('a | b\n:--- | ---\n1 | 2')?.align).toEqual(['start', 'none'])
  })

  it('reads no table without the line of dashes', () => {
    expect(read('| a | b |\n| 1 | 2 |')).toBeUndefined()
  })

  it('keeps the formatting of a cell as written', () => {
    expect(read('| **a** |\n| --- |\n| <br> |')?.cells).toEqual([['**a**'], ['<br>']])
  })
})
