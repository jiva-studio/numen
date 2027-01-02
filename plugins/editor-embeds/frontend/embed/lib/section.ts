import { parser } from '@lezer/markdown'

export interface Section {
  readonly from: number
  readonly to: number
}

export interface SectionView extends Section {
  readonly source: string
  readonly body: string
}

function getHeading(source: string, name: string): string {
  if (name.startsWith('Setext')) return source.slice(0, source.lastIndexOf('\n')).trim()
  return source
    .replace(/^\s*#+\s*/u, '')
    .replace(/\s+#+\s*$/u, '')
    .trim()
}

/** The text below a heading, up to the next heading at its level or above. */
export function findSection(text: string, title: string): Section | undefined {
  const root = parser.parse(text).topNode
  let start: number | undefined
  let level = 0
  for (let node = root.firstChild; node; node = node.nextSibling) {
    const match = /^(?:ATX|Setext)Heading([1-6])$/u.exec(node.name)
    if (!match) continue
    const depth = Number(match[1])
    if (start !== undefined) {
      if (depth <= level) return { from: start, to: node.from }
      continue
    }
    const heading = getHeading(text.slice(node.from, node.to), node.name)
    if (heading.toLowerCase() !== title.toLowerCase()) continue
    level = depth
    const end = text.indexOf('\n', node.to)
    start = end < 0 ? text.length : end + 1
  }
  return start === undefined ? undefined : { from: start, to: text.length }
}

export function replaceSection(text: string, section: Section, body: string): string {
  const before = text.slice(0, section.from)
  const after = text.slice(section.to)
  const opening = before && body && !before.endsWith('\n') ? '\n' : ''
  const closing = after && body && !body.endsWith('\n') ? '\n' : ''
  return before + opening + body + closing + after
}

/** Keep the text already being edited when an outside change moves the section. */
export function readSection(
  source: string,
  title: string,
  previous?: SectionView,
): SectionView | undefined {
  const range = findSection(source, title)
  if (!range) return undefined
  const { from, to } = range
  if (previous) {
    const text = previous.source.slice(previous.from, previous.to)
    const end = from + text.length
    if (to <= end && source.startsWith(text, from))
      return { source, from, to: end, body: previous.body }
  }
  return { source, from, to, body: source.slice(from, to) }
}

/** A separator required by the surrounding Markdown belongs to the replacement range. */
export function editSection(section: SectionView, body: string): SectionView {
  const source = replaceSection(section.source, section, body)
  const suffixLength = section.source.length - section.to
  return { source, body, from: section.from, to: source.length - suffixLength }
}
