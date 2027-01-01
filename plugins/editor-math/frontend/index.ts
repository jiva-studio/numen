import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'
import { mathSyntax } from './lib/syntax'
import { createFontSheet } from './lib/fonts'

function createRenderer(
  useFonts: ReturnType<typeof createFontSheet>,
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
      const size = display === 'block' ? 2 : 1
      const formula = language ? input.text : input.text.trim().slice(size, -size)
      const styles = element.ownerDocument.createElement('style')
      styles.textContent = css.default
      katex.default.render(formula, element, { displayMode: display === 'block', trust: false })
      element.append(styles)
      return useFonts(element.ownerDocument, css.default)
    },
  }
}

export function activate(plugin: PluginContext): void {
  const useFonts = createFontSheet()
  plugin.register.addEditorExtension?.({
    id: 'math',
    syntax: mathSyntax,
    renderers: [
      createRenderer(useFonts, 'MathInline', 'inline'),
      createRenderer(useFonts, 'MathDisplay', 'block'),
      createRenderer(useFonts, 'FencedCode', 'block', 'math'),
    ],
  })
}

export default definePlugin({ activate })
