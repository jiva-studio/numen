import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'

let sequence = 0

const renderDiagram: EditorRenderer['render'] = async (input, element, signal) => {
  const { default: mermaid } = await import('mermaid')
  if (signal.aborted) return
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    theme: 'base',
    themeCSS: `
      .node rect, .node polygon, .node circle { fill: var(--numen-raised); stroke: var(--numen-rule); }
      text, .nodeLabel, .edgeLabel { fill: var(--numen-ink); color: var(--numen-ink); }
      .flowchart-link, .messageLine0, .messageLine1 { stroke: var(--numen-ink); }
      .marker { fill: var(--numen-ink); stroke: var(--numen-ink); }
    `,
  })
  const { svg } = await mermaid.render(`numen-mermaid-${++sequence}`, input.text)
  if (signal.aborted) return
  const diagram = new DOMParser().parseFromString(svg, 'image/svg+xml').documentElement
  if (diagram.localName !== 'svg') throw new Error('Invalid SVG')
  element.replaceChildren(diagram)
}

export function activate(plugin: PluginContext): void {
  plugin.register.addEditorExtension?.({
    id: 'mermaid',
    renderers: [
      { node: 'FencedCode', display: 'block', language: 'mermaid', render: renderDiagram },
    ],
  })
}

export default definePlugin({ activate })
