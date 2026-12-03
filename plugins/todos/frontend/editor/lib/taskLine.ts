/**
 * Reads one line of a note as the backend does: a list marker, a checkbox, then the text with its
 * todo.txt fields. A field is one the backend reads: its value is valid, it is the first of its key,
 * and it is not in a code span, a wikilink or a link. testdata/grammar/line-fields.json holds the lines
 * both readers are tested with. Offsets are in the line, which is what an editor decorates.
 */

export type FieldKind = 'priority' | 'due' | 'done' | 'recurrence' | 'project' | 'context' | 'tag'

interface TaskField {
  readonly kind: FieldKind
  readonly from: number
  readonly to: number
}

export interface TaskLine {
  readonly markerFrom: number
  readonly textFrom: number
  readonly isDone: boolean
  readonly fields: readonly TaskField[]
}

const MARKER = /^(?:[-*+]|\d{1,9}[.)])[ ]+/
const BOX = /^\[(.)\](?=[ \t]|$)/u
const LEADING_PRIORITY = /^\([A-Z]\)$/
const MAX_RECURRENCE_COUNT = 999
const PREFIXED: readonly (readonly [string, FieldKind])[] = [
  ['pri:', 'priority'],
  ['due:', 'due'],
  ['done:', 'done'],
  ['rec:', 'recurrence'],
]

function skipQuotes(line: string): number {
  let at = 0
  for (;;) {
    const blanks = /^[ \t]*/.exec(line.slice(at))?.[0].length ?? 0
    if (line[at + blanks] !== '>') return at
    at += blanks + 1
  }
}

function findCodeEnd(text: string, from: number): number {
  let run = 0
  while (text[from + run] === '`') run += 1
  for (let at = from + run; at < text.length; at += 1) {
    if (text[at] !== '`') continue
    let length = 0
    while (text[at + length] === '`') length += 1
    if (length === run) return at + run
    at += length - 1
  }
  return from
}

function findLinkEnd(text: string, from: number): number {
  const closing = text.indexOf(']', from)
  if (closing < 0 || text[closing + 1] !== '(') return from
  const paren = text.indexOf(')', closing)
  return paren < 0 ? from : paren + 1
}

function findSpanEnd(text: string, at: number): number {
  if (text[at] === '`') return findCodeEnd(text, at)
  if (text.startsWith('[[', at)) {
    const end = text.indexOf(']]', at + 2)
    return end < 0 ? at : end + 2
  }
  return text[at] === '[' ? findLinkEnd(text, at) : at
}

function maskSpans(text: string): boolean[] {
  const masked = new Array<boolean>(text.length + 1).fill(false)
  for (let at = 0; at < text.length; ) {
    const end = findSpanEnd(text, at)
    if (end <= at) {
      at += 1
      continue
    }
    masked.fill(true, at, end)
    at = end
  }
  return masked
}

function isDate(value: string): boolean {
  const parts = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!parts) return false
  const [year, month, day] = [Number(parts[1]), Number(parts[2]), Number(parts[3])]
  const date = new Date(0)
  date.setUTCFullYear(year, month - 1, day)
  return (
    date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day
  )
}

function isRecurrence(value: string): boolean {
  const count = Number(/^!?(\d+)[dwmy]$/.exec(value)?.[1])
  return count >= 1 && count <= MAX_RECURRENCE_COUNT
}

const IS_VALUE: Readonly<Partial<Record<FieldKind, (value: string) => boolean>>> = {
  priority: (value) => /^[A-Z]$/.test(value),
  due: isDate,
  done: isDate,
  recurrence: isRecurrence,
}

function getPrefixedKind(
  word: string,
  [prefix, kind]: readonly [string, FieldKind],
  seen: Set<string>,
): FieldKind | undefined {
  if (seen.has(prefix)) return undefined
  seen.add(prefix)
  return IS_VALUE[kind]?.(word.slice(prefix.length)) ? kind : undefined
}

function getKind(word: string, isFirst: boolean, seen: Set<string>): FieldKind | undefined {
  if (isFirst && LEADING_PRIORITY.test(word)) return 'priority'
  const prefixed = PREFIXED.find(([prefix]) => word.startsWith(prefix))
  if (prefixed) return getPrefixedKind(word, prefixed, seen)
  if (word.length > 1 && word[0] === '+') return 'project'
  if (word.length > 1 && word[0] === '@') return 'context'
  if (word.length > 1 && word[0] === '#') return 'tag'
  return undefined
}

function readFields(line: string, textFrom: number): TaskField[] {
  const text = line.slice(textFrom)
  const masked = maskSpans(text)
  const seen = new Set<string>()
  const fields: TaskField[] = []
  let index = 0
  for (const token of text.matchAll(/[^ \t]+/g)) {
    const kind = masked[token.index] ? undefined : getKind(token[0], index === 0, seen)
    if (kind) {
      fields.push({
        kind,
        from: textFrom + token.index,
        to: textFrom + token.index + token[0].length,
      })
    }
    index += 1
  }
  return fields
}

export function readTaskLine(line: string): TaskLine | null {
  const quoted = skipQuotes(line)
  const indent = /^[ \t]*/.exec(line.slice(quoted))?.[0].length ?? 0
  const markerFrom = quoted + indent
  const marker = MARKER.exec(line.slice(markerFrom))
  if (!marker) return null
  const boxFrom = markerFrom + marker[0].length
  const box = BOX.exec(line.slice(boxFrom))
  if (!box || box[1] === ']') return null
  const afterBox = boxFrom + box[0].length
  const gap = /^[ \t]*/.exec(line.slice(afterBox))?.[0].length ?? 0
  const textFrom = afterBox + gap
  if (line.slice(textFrom).trim() === '') return null
  return {
    markerFrom,
    textFrom,
    isDone: box[1] === 'x' || box[1] === 'X',
    fields: readFields(line, textFrom),
  }
}

interface Open {
  readonly char: string
  readonly size: number
}

function readFence(
  line: string,
): { readonly char: string; readonly size: number; readonly rest: string } | undefined {
  const fence = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(line)
  if (!fence?.[1]) return undefined
  return { char: fence[1][0] ?? '`', size: fence[1].length, rest: fence[2] ?? '' }
}

function isOpening(fence: ReturnType<typeof readFence>): boolean {
  return fence !== undefined && !(fence.char === '`' && fence.rest.includes('`'))
}

function isClosing(fence: ReturnType<typeof readFence>, open: Open): boolean {
  return (
    fence !== undefined &&
    fence.char === open.char &&
    fence.size >= open.size &&
    fence.rest.trim() === ''
  )
}

export function createFenceTracker(): (line: string) => boolean {
  let open: Open | undefined
  return (line) => {
    const fence = readFence(line)
    if (open) {
      if (isClosing(fence, open)) open = undefined
      return true
    }
    if (fence && isOpening(fence)) {
      open = { char: fence.char, size: fence.size }
      return true
    }
    return false
  }
}
