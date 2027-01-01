import { parser } from '@lezer/markdown'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { describe, expect, it } from 'vitest'
import { activate } from './index'

function getTree(text: string) {
  const plugin = createMockPluginContext()
  activate(plugin)
  const syntax = plugin.getRegisteredEditorExtensions()[0]?.syntax
  if (!syntax) throw new Error('Missing math syntax')
  return parser.configure(syntax).parse(text).toString()
}

describe('math in a note', () => {
  it('recognizes a formula between words', () => {
    expect(getTree('The value is $x^2$ today.')).toContain('MathInline')
  })

  it('recognizes a display formula on one line or several lines', () => {
    expect(getTree('$$x^2$$')).toContain('MathDisplay')
    expect(getTree('$$\nx^2\n$$')).toContain('MathDisplay')
  })

  it('leaves the next line outside the display formula', () => {
    expect(getTree('$$\nx^2\n$$\nNext line')).toContain('MathDisplay,Paragraph')
  })

  it.each(['It costs $5 and $6', '\\$x$', '$ x$', '$x $', '$x$2', '`$x$`', '```txt\n$x$\n```'])(
    'leaves %s as written',
    (text) => expect(getTree(text)).not.toContain('MathInline'),
  )
})
