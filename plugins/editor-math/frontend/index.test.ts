import { parser } from '@lezer/markdown'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { describe, expect, it } from 'vitest'
import { activate } from './index'
import { createFontSheet } from './lib/fonts'

function getTree(text: string) {
  const plugin = createMockPluginContext()
  activate(plugin)
  const syntax = plugin.getRegisteredEditorExtensions()[0]?.syntax
  if (!syntax) throw new Error('Missing math syntax')
  return parser.configure(syntax).parse(text).toString()
}

describe('math in a note', () => {
  it('shares the formula fonts across shadow roots until the last formula is removed', () => {
    const useFonts = createFontSheet()
    const css = '@font-face{font-family:KaTeX_Main;src:url(data:font/woff2;base64,AA==)}'
    const first = useFonts(document, css + '.katex{color:inherit}')
    const second = useFonts(document, css)
    first.dispose()
    expect(document.head.textContent).toBe(css)
    second.dispose()
    expect(document.head.textContent).toBe('')
  })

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
