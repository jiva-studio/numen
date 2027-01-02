import type { Input } from '@lezer/common'
import type { BlockContext, InlineContext, Line, MarkdownConfig } from '@lezer/markdown'

function canOpenMath(context: InlineContext, position: number): boolean {
  return (
    context.char(position - 1) !== 36 &&
    context.char(position + 1) !== 36 &&
    !/\s/u.test(context.slice(position + 1, position + 2))
  )
}

function findDelimiter(text: string, start: number): number {
  for (let end = start; end < text.length; end++) {
    if (text[end] === '\\') {
      end++
      continue
    }
    if (text.startsWith('$$', end)) return end
  }
  return -1
}

function parseDisplayMath(context: InlineContext, position: number): number {
  if (context.char(position - 1) === 36) return -1
  const start = position - context.offset + 2
  const end = findDelimiter(context.text, start)
  if (end <= start) return -1
  return context.addElement(context.elt('MathDisplay', position, context.offset + end + 2))
}

function parseInlineMath(context: InlineContext, next: number, position: number): number {
  if (next !== 36) return -1
  if (context.char(position + 1) === 36) return parseDisplayMath(context, position)
  if (!canOpenMath(context, position)) return -1
  for (let end = position + 1; end < context.end; end++) {
    const code = context.char(end)
    if (code === 10) return -1
    if (code === 92) {
      end++
      continue
    }
    if (code !== 36) continue
    if (/\s/u.test(context.slice(end - 1, end)) || /\d/u.test(context.slice(end + 1, end + 2))) {
      return -1
    }
    return context.addElement(context.elt('MathInline', position, end + 1))
  }
  return -1
}

function findOpening(context: BlockContext, line: Line): number {
  if (!line.text.includes('$$')) return -1
  const source = line.text.slice(line.pos)
  const nodes = context.parser.parseInline(source, 0)
  let start = findDelimiter(source, 0)
  while (start >= 0) {
    const containing = nodes.find((node) => node.from <= start && start < node.to)
    if (!containing) return line.pos + start
    start = findDelimiter(source, containing.to)
  }
  return -1
}

function getQuoteDepth(prefix: string): number {
  return prefix.match(/>/gu)?.length ?? 0
}

function hasClosingDelimiter(context: BlockContext, line: Line): boolean {
  // The parser must confirm a closing delimiter before consuming any Markdown blocks.
  if (!('input' in context)) return false
  const input = context.input as Input
  const depth = getQuoteDepth(line.text.slice(0, line.basePos))
  let start = context.lineStart + line.text.length + 1
  while (start < input.length) {
    const chunk = input.chunk(start)
    const newline = chunk.indexOf('\n')
    const text = newline < 0 ? chunk : chunk.slice(0, newline)
    const prefix = /^(?:[ \t]*> ?)*[ \t]*/u.exec(text)?.[0] ?? ''
    if (getQuoteDepth(prefix) !== depth || prefix.length === text.length) return false
    if (findDelimiter(text, prefix.length) >= 0) return true
    start += text.length + 1
  }
  return false
}

function parseDisplayBlock(context: BlockContext, line: Line): boolean {
  const opening = findOpening(context, line)
  if (opening < 0 || !hasClosingDelimiter(context, line)) return false
  const from = context.lineStart + line.pos
  const prefix = line.text.slice(line.pos, opening)
  const depth = getQuoteDepth(line.text.slice(0, line.basePos))
  const markers: Line['markers'] = []
  let source = line.text.slice(line.pos)
  while (
    context.nextLine() &&
    line.pos < line.text.length &&
    getQuoteDepth(line.text.slice(0, line.basePos)) === depth
  ) {
    markers.push(...line.markers)
    const end = findDelimiter(line.text, line.pos)
    if (end >= 0) {
      const to = context.lineStart + end + 2
      const display = context.elt('MathDisplay', from + prefix.length, to, markers)
      const trailing = line.text.slice(end + 2)
      if (prefix || trailing.trim()) {
        const children = [
          ...context.parser.parseInline(prefix, from),
          display,
          ...context.parser.parseInline(trailing, to),
        ]
        context.addElement(context.elt('Paragraph', from, to + trailing.length, children))
      } else context.addElement(display)
      context.nextLine()
      return true
    }
    source += '\n' + line.text
  }
  const children = context.parser.parseInline(source, from)
  context.addElement(context.elt('Paragraph', from, from + source.length, children))
  return true
}

export const mathSyntax: MarkdownConfig = {
  defineNodes: ['MathInline', { name: 'MathDisplay', block: true }],
  parseInline: [{ name: 'MathInline', before: 'Emphasis', parse: parseInlineMath }],
  parseBlock: [
    {
      name: 'MathDisplay',
      before: 'SetextHeading',
      endLeaf: (context, line) =>
        findOpening(context, line) >= 0 && hasClosingDelimiter(context, line),
      parse: parseDisplayBlock,
    },
  ],
}
