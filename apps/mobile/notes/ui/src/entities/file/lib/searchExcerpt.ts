import type { SearchExcerpt } from './file'

const LEADING_CONTEXT = 18
const EXCERPT_LIMIT = 150

interface MatchRange {
  readonly start: number
  readonly end: number
}

export function getSearchExcerpt(text: string, ranges: readonly MatchRange[]): SearchExcerpt {
  const start = getOpening(text, ranges[0]?.start ?? 0)
  const excerpt = Array.from(text.slice(start)).slice(0, EXCERPT_LIMIT).join('')
  const end = start + excerpt.length
  const parts: SearchExcerpt[number][] = []
  let offset = start
  for (const range of ranges) {
    const matchStart = Math.max(range.start, offset)
    const matchEnd = Math.min(range.end, end)
    if (matchEnd <= matchStart) continue
    addPart(parts, text.slice(offset, matchStart), false)
    addPart(parts, text.slice(matchStart, matchEnd), true)
    offset = matchEnd
  }
  addPart(parts, text.slice(offset, end), false)
  return trimParts(parts, start > 0, end < text.length)
}

function getOpening(text: string, matchStart: number): number {
  if (matchStart <= LEADING_CONTEXT) return 0
  const start = matchStart - LEADING_CONTEXT
  const space = text.slice(start, matchStart).search(/\s/u)
  return space === -1 ? matchStart : start + space + 1
}

function addPart(parts: SearchExcerpt[number][], raw: string, isMatch: boolean): void {
  if (raw) parts.push({ text: raw.replace(/\s+/gu, ' '), isMatch })
}

function trimParts(
  parts: SearchExcerpt[number][],
  hasStart: boolean,
  hasEnd: boolean,
): SearchExcerpt {
  const first = parts.at(0)
  const last = parts.at(-1)
  if (!first || !last) return []
  parts[0] = { ...first, text: first.text.trimStart() }
  parts[parts.length - 1] = {
    ...last,
    text: last === first ? last.text.trim() : last.text.trimEnd(),
  }
  if (hasStart) parts.unshift({ text: '…', isMatch: false })
  if (hasEnd) parts.push({ text: '…', isMatch: false })
  return parts.filter((part) => part.text)
}
