import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'
import { mathSyntax } from './lib/syntax'

function createRenderer(
  node: string,
  display: EditorRenderer['display'],
  language?: string,
): EditorRenderer {
  return {
    node,
    display,
    ...(language && { language }),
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
