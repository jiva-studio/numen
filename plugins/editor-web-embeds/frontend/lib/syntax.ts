import type { InlineContext, MarkdownConfig } from '@lezer/markdown'
import { readVideo } from './address'

export function readVideoSource(source: string) {
  const value = /^!\[\]\((https:\/\/[^\s()<>]+)\)$/iu.exec(source)?.[1]
  return value ? readVideo(value) : undefined
}

function parseVideo(context: InlineContext, next: number, from: number): number {
  if (next !== 33 || context.slice(from, from + 4) !== '![](') return -1
  const source = context.slice(from, context.end)
  if (!readVideoSource(source)) return -1
  return context.addElement(context.elt('WebVideo', from, context.end))
}

export const webSyntax: MarkdownConfig = {
  defineNodes: ['WebVideo'],
  parseInline: [{ name: 'WebVideo', before: 'Image', parse: parseVideo }],
}
