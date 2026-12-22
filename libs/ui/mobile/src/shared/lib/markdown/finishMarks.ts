/** An emphasis mark with no closing mark yet: its character, how many of them are open, and the range it takes. */
interface OpenMark {
  readonly sign: string
  readonly size: number
  readonly start: number
  readonly end: number
}

/** The text read so far up to `at`, with the marks open there. */
interface Scan {
  text: string
  at: number
  open: OpenMark[]
}

const FENCE = /^[ \t]*(?:```|~~~)/gmu
const BLOCK_START = /^[ \t]*(?:$|[-*+] |\d+[.)] |#{1,6} |>|\|)/gmu
const LINK = /^!?\[(?:\[[^\]\n]*\]\]|[^\]]*\]\([^)\n]*\))/u
const UNFINISHED_WIKI_LINK = /^!?\[\[(?:[^\]\n]*\|)?([^\]\n]*)\]?$/u
const UNFINISHED_LINK = /^!?\[([^\]]*)(?:\](?:\([^)\n]*)?)?$/u
const EMPHASIS = /^(?:\*+|_+|~~)/u

const isSpace = (char: string): boolean => /^\s?$/u.test(char)
const isPunctuation = (char: string): boolean => /^[\p{P}\p{S}]$/u.test(char)
const isWord = (char: string): boolean => /^[\p{L}\p{N}]$/u.test(char)

/**
 * Finishes the inline marks at the end of Markdown that is still arriving, so no unfinished mark is drawn as text: an
 * open emphasis or code is closed, a mark with nothing after it is left out, and a link shows its words. Everything
 * before the last block, and an open code fence, stay as they are.
 */
export function finishMarks(text: string): string {
  if (Array.from(text.matchAll(FENCE)).length % 2 === 1) return text
  const start = Array.from(text.matchAll(BLOCK_START)).at(-1)?.index ?? 0
  const scan: Scan = { text: text.slice(start), at: 0, open: [] }
  while (scan.at < scan.text.length) readMark(scan)
  return text.slice(0, start) + closeMarks(scan)
}

function readMark(scan: Scan): void {
  const rest = scan.text.slice(scan.at)
  if (rest.startsWith('\\')) readEscape(scan, rest)
  else if (rest.startsWith('`')) readCode(scan, rest)
  else if (/^!?\[/u.test(rest)) readLink(scan, rest)
  else if (EMPHASIS.test(rest)) readEmphasis(scan, rest)
  else scan.at += 1
}

function readEscape(scan: Scan, rest: string): void {
  if (rest.length === 1) scan.text = scan.text.slice(0, scan.at)
  scan.at += 2
}

function readCode(scan: Scan, rest: string): void {
  const [mark = ''] = /^`+/u.exec(rest) ?? []
  const closing = Array.from(rest.slice(mark.length).matchAll(/`+/gu)).find(([run]) => run === mark)
  if (closing) {
    scan.at += mark.length + closing.index + mark.length
    return
  }
  const code = rest.slice(mark.length).replace(/`+$/u, '')
  scan.text = scan.text.slice(0, scan.at) + (code.trim() === '' ? '' : mark + code + mark)
  scan.at = scan.text.length
}

function readLink(scan: Scan, rest: string): void {
  const [link] = LINK.exec(rest) ?? []
  const [, words] = UNFINISHED_WIKI_LINK.exec(rest) ?? UNFINISHED_LINK.exec(rest) ?? []
  if (link !== undefined) scan.at += link.length
  else if (words === undefined) scan.at += 1
  else scan.text = scan.text.slice(0, scan.at) + words
}

function readEmphasis(scan: Scan, rest: string): void {
  const [mark = ''] = EMPHASIS.exec(rest) ?? []
  const start = scan.at
  const end = start + mark.length
  const sign = mark.charAt(0)
  const before = scan.text.charAt(start - 1)
  const after = scan.text.charAt(end)
  scan.at = end
  const size = canClose(sign, before, after) ? closeRun(scan, sign, mark.length) : mark.length
  if (after === '') {
    if (size > 0) scan.text = scan.text.slice(0, start)
    return
  }
  if (size > 0 && canOpen(mark, before, after)) scan.open.push({ sign, size, start, end })
}

function canClose(sign: string, before: string, after: string): boolean {
  if (isSpace(before) || (sign === '_' && isWord(after))) return false
  return !isPunctuation(before) || isSpace(after) || isPunctuation(after)
}

function canOpen(mark: string, before: string, after: string): boolean {
  // One `*` inside a word is most often a multiplication.
  if (isSpace(after) || (isWord(before) && (mark.length === 1 || mark.startsWith('_'))))
    return false
  return !isPunctuation(after) || isSpace(before) || isPunctuation(before)
}

function closeRun(scan: Scan, sign: string, size: number): number {
  let left = size
  while (left > 0) {
    const index = scan.open.map((mark) => mark.sign).lastIndexOf(sign)
    const mark = scan.open[index]
    // A run at the end that is shorter than the open mark is the first part of its closing mark.
    if (!mark || (left < mark.size && scan.at === scan.text.length)) return left
    scan.open.length = index
    if (mark.size > left) scan.open.push({ ...mark, size: mark.size - left })
    left -= Math.min(left, mark.size)
  }
  return left
}

function closeMarks({ text, open }: Scan): string {
  if (open.length === 0) return text
  let body = text.trimEnd()
  const space = text.slice(body.length)
  for (const mark of [...open].reverse()) {
    body = body.length <= mark.end ? body.slice(0, mark.start) : body + mark.sign.repeat(mark.size)
  }
  return body + space
}
