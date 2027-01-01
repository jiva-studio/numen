import { parser } from '@lezer/markdown'

export interface Section {
  readonly from: number
  readonly to: number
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
