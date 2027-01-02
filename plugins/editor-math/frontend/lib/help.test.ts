import { GFM, parser } from '@lezer/markdown'
import { describe, expect, it } from 'vitest'
import help from '../../help/math.md?raw'
import { mathSyntax } from './syntax'

const examples = [...help.matchAll(/^(`{3,})markdown\n([\s\S]*?)\n\1$/gmu)].map(
  (match) => match[2]!,
)

function getFormulas(text: string): string[] {
  const formulas: string[] = []
  parser
    .configure([GFM, mathSyntax])
    .parse(text)
    .iterate({
      enter: (node) => {
        const source = text.slice(node.from, node.to)
        if (node.name === 'MathInline' || node.name === 'MathDisplay') formulas.push(source)
        if (node.name === 'FencedCode' && source.startsWith('```math')) formulas.push(source)
      },
    })
  return formulas
}

describe('the examples of the help of formulas', () => {
  it('finds one formula in each example', () => {
    expect(examples.map(getFormulas)).toEqual([['$d = vt$'], [examples[1]], [examples[2]]])
  })

  it.each([
    '$ x$',
    '$x $',
    'It costs $20 and $30.',
    '$x$5',
    '$a\nb$',
    '$$\na\n\nb\n$$',
    '`$x$`',
    '```\n$x$\n```',
    '\\$x\\$',
  ])('finds no formula in %j, as the limits say', (text) => {
    expect(getFormulas(text)).toEqual([])
  })

  it('reads $$ inside a sentence as a display formula', () => {
    expect(getFormulas('Here $$x^2$$ it is.')).toEqual(['$$x^2$$'])
  })
})
