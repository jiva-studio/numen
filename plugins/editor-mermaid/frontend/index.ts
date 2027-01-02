import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'

// SVG styles inherit the window tokens when the diagram moves into the editor's shadow root.
const ink = 'var(--numen-ink)'
const raised = 'var(--numen-raised)'
const rule = 'var(--numen-rule)'

const themeVariables = {
  mainBkg: raised,
  primaryTextColor: ink,
  primaryBorderColor: rule,
  flowchartEdgeLabelBackground: raised,
  flowchartEdgeLabelColor: ink,
  stateLabelColor: ink,
  stateBkg: raised,
  transitionColor: ink,
  arrowheadColor: ink,
  clusterBkg: raised,
  textColor: ink,
  titleColor: ink,
  classText: ink,
  lineColor: ink,
  sequenceNumberColor: 'var(--numen-surface)',
  nodeTextColor: ink,
  nodeBorder: ink,
  actorTextColor: ink,
  actorBkg: raised,
  actorBorder: rule,
  actorLineColor: ink,
  signalColor: ink,
  signalTextColor: ink,
  labelBoxBkgColor: raised,
  labelBoxBorderColor: rule,
  labelTextColor: ink,
  loopTextColor: ink,
  noteTextColor: ink,
  gridColor: rule,
  sectionBkgColor: raised,
  sectionBkgColor2: raised,
  altSectionBkgColor: raised,
  taskBkgColor: raised,
  taskBorderColor: ink,
  taskTextColor: ink,
  taskTextDarkColor: ink,
  taskTextOutsideColor: ink,
  activeTaskBkgColor: raised,
  doneTaskBkgColor: raised,
  pieTitleTextColor: ink,
  pieLegendTextColor: ink,
  pieSectionTextColor: '#222',
  pieOpacity: '1',
}

const renderDiagram: EditorRenderer['render'] = async (input, element, signal) => {
  const { default: mermaid } = await import('mermaid')
  if (signal.aborted) return
  for (const [name, value] of Object.entries(themeVariables)) {
    element.style.setProperty(`--mermaid-${name}`, value)
  }
  mermaid.initialize({
    startOnLoad: false,
    suppressErrorRendering: true,
    securityLevel: 'strict',
    theme: 'base',
  })
  const { svg } = await mermaid.render(`numen-mermaid-${crypto.randomUUID()}`, input.text)
  if (signal.aborted) return
  // Mermaid labels inside foreignObject use HTML void elements.
  const diagram = new DOMParser().parseFromString(svg, 'text/html').body.firstElementChild
  if (!(diagram instanceof SVGSVGElement)) throw new Error('Invalid SVG')
  // Keep labels readable when the diagram is much wider than the note.
  const width = diagram.viewBox?.baseVal.width
  if (width) diagram.style.minWidth = `${width * 0.8}px`
  diagram.style.height = 'auto'
  element.style.overflowX = 'auto'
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
