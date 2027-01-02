import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'
import { mathSyntax } from './lib/syntax'
import { getDisplayFormula } from './lib/displayFormula'
import { createMathStyles } from './ui/fonts'

let useStyles: ReturnType<typeof createMathStyles> | undefined

function createRenderer(
  node: string,
  display: EditorRenderer['display'],
  language = '',
): EditorRenderer {
  return {
    node,
    display,
    language,
    render: async (input, element, signal) => {
      const [katex, css] = await Promise.all([
        import('katex'),
        import('katex/dist/katex.min.css?inline'),
      ])
      if (signal.aborted) return
      const formula = language
        ? input.text
        : display === 'block'
          ? getDisplayFormula(input.text)
          : input.text.slice(1, -1)
      katex.default.render(formula, element, { displayMode: display === 'block', trust: false })
      useStyles ??= createMathStyles(css.default)
      return useStyles(element)
    },
  }
}

export function activate(plugin: PluginContext): void {
  plugin.register.addEditorExtension?.({
    id: 'math',
    syntax: mathSyntax,
    renderers: [
      createRenderer('MathInline', 'inline'),
      createRenderer('MathDisplay', 'block'),
      createRenderer('FencedCode', 'block', 'math'),
    ],
  })
}

export default definePlugin({ activate })
