import { parser } from '@lezer/markdown'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { describe, expect, it } from 'vitest'
import { activate } from './index'
import { createMathStyles } from './ui/fonts'

function getTree(text: string) {
  const plugin = createMockPluginContext()
  activate(plugin)
  const syntax = plugin.getRegisteredEditorExtensions()[0]?.syntax
  if (!syntax) throw new Error('Missing math syntax')
  return parser.configure(syntax).parse(text).toString()
}

describe('math in a note', () => {
  it('shares the formula fonts across shadow roots until the last formula is removed', () => {
    const css = '@font-face{font-family:KaTeX_Main;src:url(data:font/woff2;base64,AA==)}'
    const layout = '.katex{color:inherit}'
    const useStyles = createMathStyles(css + layout)
    const root = document.createElement('div').attachShadow({ mode: 'open' })
    const other = document.createElement('div').attachShadow({ mode: 'open' })
    const first = useStyles(root.appendChild(document.createElement('span')))
    const second = useStyles(root.appendChild(document.createElement('span')))
    const third = useStyles(other.appendChild(document.createElement('span')))
    first.dispose()
    expect(document.head.textContent).toBe(css)
    expect(root.textContent).toBe(layout)
    expect(other.textContent).toBe(layout)
    second.dispose()
    expect(root.textContent).toBe('')
    expect(document.head.textContent).toBe(css)
    third.dispose()
    expect(other.textContent).toBe('')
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
