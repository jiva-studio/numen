import type { InlineContext, MarkdownConfig } from '@lezer/markdown'
import { readVideo } from './address'

export function readVideoSource(source: string) {
  const value = /^!\[\]\((https:\/\/[^\s()<>]+)\)$/iu.exec(source)?.[1]
  return value ? readVideo(value) : undefined
}

function parseVideo(context: InlineContext, next: number, from: number): number {
  if (next !== 33 || context.slice(from, from + 4) !== '![](') return -1
  if (from > context.offset && context.char(from - 1) !== 10) return -1
  let end = from + 4
  while (end < context.end && context.char(end) !== 10) end++
  const source = context.slice(from, end).trimEnd()
  if (!readVideoSource(source)) return -1
  return context.addElement(context.elt('WebVideo', from, from + source.length))
}

export const webSyntax: MarkdownConfig = {
  defineNodes: ['WebVideo'],
  parseInline: [{ name: 'WebVideo', before: 'Image', parse: parseVideo }],
}
