import type { BlockContext, InlineContext, LeafBlock, MarkdownConfig } from '@lezer/markdown'

function canOpenMath(context: InlineContext, position: number): boolean {
  return (
    context.char(position - 1) !== 36 &&
    context.char(position + 1) !== 36 &&
    !/\s/u.test(context.slice(position + 1, position + 2))
  )
}

function getDisplayEnd(text: string, start: number): number {
  for (let end = start + 2; end < text.length; end++) {
    if (text[end] === '\\') {
      end++
      continue
    }
    if (text.startsWith('$$', end)) return end === start + 2 ? -1 : end + 2
  }
  return -1
}

function parseDisplayMath(context: InlineContext, position: number): number {
  if (context.char(position - 1) === 36) return -1
  const end = getDisplayEnd(context.text, position - context.offset)
  if (end < 0) return -1
  return context.addElement(context.elt('MathDisplay', position, context.offset + end))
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

function finishDisplay(context: BlockContext, block: LeafBlock): boolean {
  const source = block.content.trimEnd()
  if (!source.endsWith('$$') || getDisplayEnd(source, 0) !== source.length) return false
  context.addLeafElement(
    block,
    context.elt('MathDisplay', block.start, block.start + source.length),
  )
  return true
}

export const mathSyntax: MarkdownConfig = {
  defineNodes: ['MathInline', { name: 'MathDisplay', block: true }],
  parseInline: [{ name: 'MathInline', before: 'Emphasis', parse: parseInlineMath }],
  parseBlock: [
    {
      name: 'MathDisplay',
      before: 'SetextHeading',
      leaf: (_, leaf) => {
        if (!leaf.content.startsWith('$$')) return null
        return {
          nextLine: (context, _, block) => finishDisplay(context, block),
          finish: finishDisplay,
        }
      },
    },
  ],
}
