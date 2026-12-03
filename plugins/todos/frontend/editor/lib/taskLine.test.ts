import { describe, expect, it } from 'vitest'
import { createFenceTracker, readTaskLine } from './taskLine'
import lines from '../../../testdata/grammar/line-fields.json?raw'

const kinds = (line: string) =>
  readTaskLine(line)?.fields.map((one) => [one.kind, line.slice(one.from, one.to)])

describe('readTaskLine', () => {
  it('reads an open and a done task, whatever the list marker', () => {
    expect(readTaskLine('- [ ] write')?.isDone).toBe(false)
    expect(readTaskLine('* [x] write')?.isDone).toBe(true)
    expect(readTaskLine('1. [X] write')?.isDone).toBe(true)
  })

  it('starts the task at the list marker and its text after the checkbox', () => {
    const task = readTaskLine('  > - [ ] write')
    expect(task?.markerFrom).toBe(4)
    expect(task?.textFrom).toBe(10)
  })

  it('reads no task from a line that is not one', () => {
    for (const line of ['- plain', '-[ ] glued', '- [] empty', '- [ ]', '- [ ]x', 'text - [ ] a'])
      expect(readTaskLine(line)).toBeNull()
  })

  it('finds the fields of the line', () => {
    expect(
      kinds('- [ ] (A) call mum due:2026-11-20 +home @phone rec:1w pri:B done:2026-11-01'),
    ).toEqual([
      ['priority', '(A)'],
      ['due', 'due:2026-11-20'],
      ['project', '+home'],
      ['context', '@phone'],
      ['recurrence', 'rec:1w'],
      ['priority', 'pri:B'],
      ['done', 'done:2026-11-01'],
    ])
  })

  it('takes a priority in brackets only first, and leaves a lone prefix alone', () => {
    expect(kinds('- [ ] call (A) due: + @ #')).toEqual([])
  })

  it('leaves the fields written in a code span alone, including double-backtick spans', () => {
    expect(kinds('- [ ] run `due:2026-11-20 @x` now')).toEqual([])
    expect(kinds('- [ ] run `` ` +home `` now')).toEqual([])
  })

  it('rejects a closing bracket inside the checkbox and whitespace-only task text', () => {
    expect(readTaskLine('- []] text')).toBeNull()
    expect(readTaskLine('- [ ]   \t  ')).toBeNull()
  })
})

const findFencedLines = (lines: string[]) => lines.map(createFenceTracker())

describe('createFenceTracker', () => {
  it('marks the lines of a fenced block and its fences', () => {
    const lines = ['a', '```ts', '- [ ] x', '```', 'b', '~~~', 'c', '~~~~', 'd']
    expect(findFencedLines(lines)).toEqual([
      false,
      true,
      true,
      true,
      false,
      true,
      true,
      true,
      false,
    ])
  })

  it('keeps a block open until a fence as long as its opening', () => {
    expect(findFencedLines(['````', '```', 'x', '````', 'y'])).toEqual([
      true,
      true,
      true,
      true,
      false,
    ])
  })

  it('enforces CommonMark fence opening and closing rules for info strings and fence characters', () => {
    // Backtick info strings containing backticks do not open a fence; tilde fences may contain backticks.
    expect(findFencedLines(['```foo`bar', '- [ ] x'])).toEqual([false, false])
    expect(findFencedLines(['~~~foo`bar', '- [ ] x', '~~~', 'after'])).toEqual([
      true,
      true,
      true,
      false,
    ])

    // Closing fences must match the opening character and have only trailing whitespace.
    expect(findFencedLines(['```', '~~~', '``` text', '```   ', 'after'])).toEqual([
      true,
      true,
      true,
      true,
      false,
    ])
  })
})

interface GrammarValues {
  priority: string
  due: string
  doneOn: string
  recurrence: string
  projects: string[]
  contexts: string[]
}

interface GrammarCase {
  name: string
  line: string
  isTask: boolean
  status?: 'open' | 'done' | 'other'
  values?: GrammarValues
}

const grammar: GrammarCase[] = JSON.parse(lines)

function readValues(
  line: string,
  task: NonNullable<ReturnType<typeof readTaskLine>>,
): GrammarValues {
  const values: GrammarValues = {
    priority: '',
    due: '',
    doneOn: '',
    recurrence: '',
    projects: [],
    contexts: [],
  }
  for (const field of task.fields) {
    const text = line.slice(field.from, field.to)
    if (field.kind === 'priority' && values.priority === '')
      values.priority = text.at(-1) === ')' ? (text[1] ?? '') : text.slice(4)
    if (field.kind === 'due') values.due = text.slice(4)
    if (field.kind === 'done') values.doneOn = text.slice(5)
    if (field.kind === 'recurrence') values.recurrence = text
    if (field.kind === 'project' && !values.projects.includes(text.slice(1)))
      values.projects.push(text.slice(1))
    if (field.kind === 'context' && !values.contexts.includes(text.slice(1)))
      values.contexts.push(text.slice(1))
  }
  return values
}

describe('readTaskLine over the lines the backend is tested with', () => {
  it.each(grammar)('reads $name as the backend does', (one) => {
    const task = readTaskLine(one.line)
    if (!one.isTask) {
      expect(task).toBeNull()
      return
    }
    expect(task).not.toBeNull()
    if (!task) return
    expect(task.isDone).toBe(one.status === 'done')
    expect(readValues(one.line, task)).toStrictEqual(one.values)
  })
})
