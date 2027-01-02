import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'

const renderDiagram: EditorRenderer['render'] = async (input, element, signal) => {
  const { default: mermaid } = await import('mermaid')
  if (signal.aborted) return
  mermaid.initialize({
    startOnLoad: false,
    suppressErrorRendering: true,
    securityLevel: 'strict',
    theme: 'base',
    themeCSS: `
      .node rect, .node polygon, .node circle { fill: var(--numen-raised); stroke: var(--numen-rule); }
      text, .nodeLabel, .edgeLabel { fill: var(--numen-ink); color: var(--numen-ink); }
      .flowchart-link, .messageLine0, .messageLine1 { stroke: var(--numen-ink); }
      .marker { fill: var(--numen-ink); stroke: var(--numen-ink); }
    `,
  })
  const { svg } = await mermaid.render(`numen-mermaid-${crypto.randomUUID()}`, input.text)
  if (signal.aborted) return
  // Mermaid labels inside foreignObject use HTML void elements.
  const diagram = new DOMParser().parseFromString(svg, 'text/html').body.firstElementChild
  if (diagram?.localName !== 'svg') throw new Error('Invalid SVG')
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
