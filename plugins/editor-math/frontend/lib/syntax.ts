import type { BlockContext, InlineContext, LeafBlock, MarkdownConfig } from '@lezer/markdown'

function canOpenMath(context: InlineContext, position: number): boolean {
  return (
    context.char(position - 1) !== 36 &&
    context.char(position + 1) !== 36 &&
    !/\s/u.test(context.slice(position + 1, position + 2))
  )
}

function parseInlineMath(context: InlineContext, next: number, position: number): number {
  if (next !== 36 || !canOpenMath(context, position)) return -1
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
  if (source.length <= 4 || !source.endsWith('$$')) return false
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
