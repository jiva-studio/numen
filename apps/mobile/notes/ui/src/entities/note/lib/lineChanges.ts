/** Lines `start` to `end` (exclusive) of a text, replaced with `lines`. */
export interface LineChange {
  readonly start: number
  readonly end: number
  readonly lines: readonly string[]
}

/** Characters `start` to `end` (exclusive) of a text, replaced with `text`. */
export interface TextChange {
  readonly start: number
  readonly end: number
  readonly text: string
}

/** The furthest line of the first text an edit reaches, by diagonal: that line minus the line of the second text. */
type ReachedLines = ReadonlyMap<number, number>

interface LinePair {
  readonly line: number
  readonly nextLine: number
}

/** The time and the memory of the search grow with the square of the number of different lines. */
const MAX_DIFFERENT_LINES = 1_000

function countEqualAtStart(text: ArrayLike<string>, next: ArrayLike<string>): number {
  const limit = Math.min(text.length, next.length)
  let count = 0
  while (count < limit && text[count] === next[count]) count += 1
  return count
}

function countEqualAtEnd(text: ArrayLike<string>, next: ArrayLike<string>, limit: number): number {
  let count = 0
  while (count < limit && text[text.length - 1 - count] === next[next.length - 1 - count])
    count += 1
  return count
}

const getPreviousDiagonal = (reached: ReachedLines, diagonal: number): number =>
  (reached.get(diagonal - 1) ?? -1) < (reached.get(diagonal + 1) ?? -1)
    ? diagonal + 1
    : diagonal - 1

function findShortestEdit(text: readonly string[], next: readonly string[]): ReachedLines[] | null {
  const steps: ReachedLines[] = []
  let reached: ReachedLines = new Map([[1, 0]])
  for (let distance = 0; distance <= MAX_DIFFERENT_LINES; distance += 1) {
    steps.push(reached)
    const furthest = new Map<number, number>()
    for (let diagonal = -distance; diagonal <= distance; diagonal += 2) {
      const previous = getPreviousDiagonal(reached, diagonal)
      let line = (reached.get(previous) ?? 0) + (previous < diagonal ? 1 : 0)
      while (
        line < text.length &&
        line - diagonal < next.length &&
        text[line] === next[line - diagonal]
      )
        line += 1
      if (line >= text.length && line - diagonal >= next.length) return steps
      furthest.set(diagonal, line)
    }
    reached = furthest
  }
  return null
}

function findKeptLines(text: readonly string[], next: readonly string[]): LinePair[] {
  const pairs: LinePair[] = []
  let line = text.length
  let nextLine = next.length
  for (const reached of (findShortestEdit(text, next) ?? []).reverse()) {
    const diagonal = getPreviousDiagonal(reached, line - nextLine)
    const previousLine = reached.get(diagonal) ?? 0
    while (line > previousLine && nextLine > previousLine - diagonal) {
      line -= 1
      nextLine -= 1
      pairs.push({ line, nextLine })
    }
    line = previousLine
    nextLine = previousLine - diagonal
  }
  return pairs.reverse()
}

/** The changes that make `text` into `next`, in order; a long edit of most lines is one change. */
export function findLineChanges(text: readonly string[], next: readonly string[]): LineChange[] {
  const head = countEqualAtStart(text, next)
  const tail = countEqualAtEnd(text, next, Math.min(text.length, next.length) - head)
  const middle = text.slice(head, text.length - tail)
  const nextMiddle = next.slice(head, next.length - tail)
  const kept = [
    ...findKeptLines(middle, nextMiddle),
    { line: middle.length, nextLine: nextMiddle.length },
  ]

  const changes: LineChange[] = []
  let line = 0
  let nextLine = 0
  for (const pair of kept) {
    if (pair.line > line || pair.nextLine > nextLine) {
      changes.push({
        start: head + line,
        end: head + pair.line,
        lines: nextMiddle.slice(nextLine, pair.nextLine),
      })
    }
    line = pair.line + 1
    nextLine = pair.nextLine + 1
  }
  return changes
}

/**
 * Divides a change into one for each line where it says what each line became: a change to as many lines as there
 * were, or to none.
 */
export function divideChange(
  text: readonly string[],
  { start, end, lines }: LineChange,
): readonly LineChange[] {
  if (lines.length > 0 && lines.length !== end - start) return [{ start, end, lines }]
  return text.slice(start, end).flatMap((line, index) => {
    const next = lines.slice(index, index + 1)
    return next[0] === line ? [] : [{ start: start + index, end: start + index + 1, lines: next }]
  })
}

const splitLines = (text: string): readonly string[] => text.match(/[^\n]*\n|[^\n]+$/gu) ?? []

/** The changes that make `text` into `next`, in order, each cut down to the characters that differ. */
export function findTextChanges(text: string, next: string): TextChange[] {
  const lines = splitLines(text)
  const offsets = [0]
  for (const line of lines) offsets.push((offsets.at(-1) ?? 0) + line.length)

  const changes = findLineChanges(lines, splitLines(next)).flatMap((change) =>
    change.lines.length === 0 ? [change] : divideChange(lines, change),
  )
  return changes.map((change) => {
    const start = offsets[change.start] ?? text.length
    const end = offsets[change.end] ?? text.length
    const before = text.slice(start, end)
    const after = change.lines.join('')
    const head = countEqualAtStart(before, after)
    const tail = countEqualAtEnd(before, after, Math.min(before.length, after.length) - head)
    return {
      start: start + head,
      end: end - tail,
      text: after.slice(head, after.length - tail),
    }
  })
}
