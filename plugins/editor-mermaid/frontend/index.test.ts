import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { afterEach, expect, it, vi } from 'vitest'
import { activate } from './index'

vi.mock('mermaid', () => ({
  default: {
    initialize: vi.fn(),
    render: vi.fn().mockResolvedValue({
      svg: '<svg><foreignObject><div>First<br>Second</div></foreignObject></svg>',
    }),
  },
}))

it('registers a renderer for Mermaid fences alone', () => {
  const plugin = createMockPluginContext()
  activate(plugin)
  const [registration] = plugin.getRegisteredEditorExtensions()
  expect(registration?.renderers).toMatchObject([
    { node: 'FencedCode', language: 'mermaid', display: 'block' },
  ])
})

it('renders a diagram with a line break in the label', async () => {
  const { default: mermaid } = await import('mermaid')
  const plugin = createMockPluginContext()
  activate(plugin)
  const renderer = plugin.getRegisteredEditorExtensions()[0]?.renderers?.[0]
  const element = document.createElement('div')
  await renderer?.render(
    {
      source: 'classDiagram',
      text: 'classDiagram',
      language: 'mermaid',
      path: 'Survey.md',
      isReadOnly: true,
    },
    element,
    new AbortController().signal,
  )
  expect(element.querySelector('svg foreignObject br')).toBeTruthy()
  const config = vi.mocked(mermaid.initialize).mock.calls[0]?.[0]
  expect(config?.suppressErrorRendering).toBe(true)
  expect(element.querySelector('svg')?.textContent).toBe('FirstSecond')
  expect(config?.securityLevel).toBe('strict')
})

afterEach(() => vi.unstubAllGlobals())

it('switches a wide diagram between the note width and full size', async () => {
  let measure: (width: number) => void = () => {}
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(callback: (entries: { contentRect: { width: number } }[]) => void) {
        measure = (width) => callback([{ contentRect: { width } }])
      }
      observe() {}
      disconnect() {}
    },
  )
  // jsdom has no SVG geometry.
  Object.defineProperty(SVGSVGElement.prototype, 'viewBox', {
    configurable: true,
    get: () => ({ baseVal: { width: 1000 } }),
  })
  const plugin = createMockPluginContext()
  activate(plugin)
  const renderer = plugin.getRegisteredEditorExtensions()[0]?.renderers?.[0]
  const element = document.createElement('div')
  const opened = vi.fn()
  element.addEventListener('click', opened)
  const result = await renderer?.render(
    {
      source: 'flowchart LR',
      text: 'flowchart LR',
      language: 'mermaid',
      path: 'Survey.md',
      isReadOnly: false,
    },
    element,
    new AbortController().signal,
  )
  const diagram = element.querySelector('svg:not(button svg)') as SVGSVGElement
  const button = element.querySelector('button') as HTMLButtonElement

  measure(360)
  expect(button.closest('[hidden]')).toBeNull()
  expect(diagram.style.minWidth).toBe('')
  button.click()
  expect(diagram.style.minWidth).toBe('800px')
  expect(button.getAttribute('aria-pressed')).toBe('true')
  button.click()
  expect(diagram.style.minWidth).toBe('')
  expect(opened).not.toHaveBeenCalled()

  measure(900)
  expect(button.closest('[hidden]')).not.toBeNull()
  result?.dispose()
  expect(element.querySelector('button')).toBeNull()
  Reflect.deleteProperty(SVGSVGElement.prototype, 'viewBox')
})
