import { GFM, parser } from '@lezer/markdown'
import { describe, expect, it } from 'vitest'
import { mathSyntax } from './syntax'

function getDisplays(text: string): string[] {
  const displays: string[] = []
  parser
    .configure([GFM, mathSyntax])
    .parse(text)
    .iterate({
      enter: (node) => {
        if (node.name === 'MathDisplay') displays.push(text.slice(node.from, node.to))
      },
    })
  return displays
}

describe('display math ranges', () => {
  it.each(['costs $$ 5', '$$', 'Before $$x'])('preserves Markdown blocks below %s', (line) => {
    const text = line + '\n- item\n```js\nconst x = 1\n```\n# Heading'
    const tree = parser.configure([GFM, mathSyntax]).parse(text)
    expect(tree.toString()).toBe(parser.configure(GFM).parse(text).toString())
  })

  it('keeps the prose before and after each formula outside the range', () => {
    expect(getDisplays('Before $$x$$ and $$y$$ after.')).toEqual(['$$x$$', '$$y$$'])
  })

  it('recognizes a multiline formula in the same paragraph as preceding text', () => {
    expect(getDisplays('Before\n$$\nx^2\n$$\nAfter')).toEqual(['$$\nx^2\n$$'])
  })

  it('recognizes formulas after text in a quote and keeps the written continuation markers', () => {
    expect(getDisplays('> Before $$x$$ and $$\n> y^2\n> $$ after.')).toEqual([
      '$$x$$',
      '$$\n> y^2\n> $$',
    ])
  })

  it('recognizes a standalone multiline formula in a nested quote', () => {
    expect(getDisplays('> > $$\n> > x^2\n> > $$\n> > After')).toEqual(['$$\n> > x^2\n> > $$'])
  })

  it.each(['- x', '+ x', '# x', '-x', '+x', '#x'])(
    'keeps %s inside a display formula after a paragraph',
    (line) => {
      const formula = `$$\n${line}\n$$`
      expect(getDisplays(`Before\n${formula}\nAfter`)).toEqual([formula])
    },
  )

  it('keeps list and heading markers inside a formula in a quote', () => {
    const formula = '$$\n> - x\n> + y\n> # z\n> $$'
    expect(getDisplays(`> Before\n> ${formula}\n> After`)).toEqual([formula])
  })

  it('recognizes a multiline formula immediately after prose on the same line', () => {
    expect(getDisplays('Before $$x$$ and $$\n- y\n$$ after.')).toEqual(['$$x$$', '$$\n- y\n$$'])
  })

  it('leaves a new paragraph after an unfinished formula independent', () => {
    expect(getDisplays('$$\n- x\n\nNext $$y$$.')).toEqual(['$$y$$'])
  })

  it('skips an escaped closing delimiter inside a formula', () => {
    expect(getDisplays('Before $$x \\$$ y$$ after.')).toEqual(['$$x \\$$ y$$'])
  })

  it.each(['\\$$x$$', 'Before $$x', 'Before `$$x$$`', '```txt\n$$x$$\n```'])(
    'leaves %s as written',
    (text) => expect(getDisplays(text)).toEqual([]),
  )
})
