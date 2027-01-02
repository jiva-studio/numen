import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'
import { mathSyntax } from './lib/syntax'
import { getDisplayFormula } from './lib/displayFormula'
import { createMathStyles } from './ui/fonts'

let useStyles: ReturnType<typeof createMathStyles> | undefined

const formulaLayout = `
  .katex-display { overflow: auto hidden; }
  .katex-display > .katex { width: max-content; min-width: 100%; }
  .cm-inline-math {
    display: inline-block;
    max-width: 100%;
    overflow: auto hidden;
    vertical-align: middle;
    white-space: nowrap;
  }
`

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
      let formula = input.text
      if (!language) {
        formula = display === 'block' ? getDisplayFormula(input.text) : input.text.slice(1, -1)
      }
      katex.default.render(formula, element, { displayMode: display === 'block', trust: false })
      if (display === 'inline') element.classList.add('cm-inline-math')
      useStyles ??= createMathStyles(css.default + formulaLayout)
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
